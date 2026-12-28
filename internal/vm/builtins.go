package vm

import (
	"container/heap"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"hash/crc32"
	"html"
	"ichor/internal/ast"
	"math"
	"math/bits"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"
)

func (v *VM) evalCall(x *ast.CallExpr, env *Env) (*Value, signal) {
	args := make([]*Value, 0, len(x.Args))
	for _, a := range x.Args {
		av, sig := v.evalExpr(a.Val, env)
		if sig.kind != flowNone {
			return nil, sig
		}
		args = append(args, av)
	}

	if id, ok := x.Callee.(*ast.IdentExpr); ok {
		// Built-in IO & utilities
		switch id.Name {
		case "println":
			parts := make([]string, len(args))
			for i, a := range args {
				parts[i] = a.String()
			}
			fmt.Fprintln(v.Stdout, strings.Join(parts, " "))
			return &Value{Kind: ValUnit}, signal{}
		case "print":
			for _, a := range args {
				fmt.Fprint(v.Stdout, a.String())
			}
			return &Value{Kind: ValUnit}, signal{}
		case "eprintln":
			parts := make([]string, len(args))
			for i, a := range args {
				parts[i] = a.String()
			}
			fmt.Fprintln(v.Stderr, strings.Join(parts, " "))
			return &Value{Kind: ValUnit}, signal{}
		case "eprint":
			for _, a := range args {
				fmt.Fprint(v.Stderr, a.String())
			}
			return &Value{Kind: ValUnit}, signal{}
		case "to_str":
			if len(args) > 0 {
				return &Value{Kind: ValStr, Str: args[0].String()}, signal{}
			}
			return &Value{Kind: ValStr, Str: ""}, signal{}
		case "panic":
			msg := "panic"
			if len(args) > 0 {
				msg = args[0].String()
			}
			panic(msg)
		}
		// Refined type constructor (e.g. `Percent(42)`) is zero-cost identity at runtime!
		if v.chk != nil {
			if _, isRef := v.chk.Refined[id.Name]; isRef && len(args) == 1 {
				return args[0], signal{}
			}
		}
		// Named handler instantiation `MyHandler(args...)`
		if hd, ok2 := v.handlers[id.Name]; ok2 {
			henv := newEnv(env)
			for i, pr := range hd.Params {
				if i < len(args) {
					henv.define(pr.Name, args[i])
				}
			}
			return &Value{Kind: ValHandlerVal, Handler: &HandlerInstance{Kind: "user", Decl: hd, Env: henv}}, signal{}
		}
		// Local closure variable?
		if val, ok2 := env.get(id.Name); ok2 && val.Kind == ValClosure {
			return v.callClosure(val.Closure, args, env)
		}
		// Top-level function
		if fn, ok2 := v.fns[id.Name]; ok2 {
			return v.callFn(fn, args, env)
		}
	}

	callee, sig := v.evalExpr(x.Callee, env)
	if sig.kind != flowNone {
		return nil, sig
	}
	if callee != nil && callee.Kind == ValClosure {
		return v.callClosure(callee.Closure, args, env)
	}
	return &Value{Kind: ValUnit}, signal{}
}

func (v *VM) callClosure(cl *ClosureVal, args []*Value, callerEnv *Env) (*Value, signal) {
	cenv := newEnv(cl.Env)
	cenv.effFrames = callerEnv.effFrames
	cenv.simClock = callerEnv.simClock
	cenv.fixedClock = callerEnv.fixedClock
	cenv.memFS = callerEnv.memFS
	for i, pr := range cl.Params {
		if i < len(args) {
			cenv.define(pr.Name, args[i])
		}
	}
	val, sig := v.evalExpr(cl.Body, cenv)
	if sig.kind == flowReturn {
		return sig.val, signal{}
	}
	return val, sig
}

func (v *VM) evalMethodCall(x *ast.MethodCallExpr, env *Env) (*Value, signal) {
	// 1. Check static / namespace / effect / module / enum calls BEFORE evaluating receiver as a value!
	if id, ok := x.Receiver.(*ast.IdentExpr); ok {
		if _, isLocal := env.get(id.Name); !isLocal {
			// Comptime Type Reflection: `Type.fields(Point)`, `Type.name(Point)`!
			if id.Name == "Type" && len(x.Args) == 1 {
				tname := ""
				if tid, ok2 := x.Args[0].Val.(*ast.IdentExpr); ok2 {
					tname = tid.Name
				}
				switch x.Method {
				case "name":
					return &Value{Kind: ValStr, Str: tname}, signal{}
				case "fields":
					var metas []*Value
					if sd, ok2 := v.structs[tname]; ok2 {
						for _, fl := range sd.Fields {
							metas = append(metas, &Value{Kind: ValFieldMeta, Str: fl.Name})
						}
					}
					return &Value{Kind: ValVec, Elems: metas}, signal{}
				case "field_count":
					if sd, ok2 := v.structs[tname]; ok2 {
						return &Value{Kind: ValInt, Int: int64(len(sd.Fields))}, signal{}
					}
					return &Value{Kind: ValInt, Int: 0}, signal{}
				}
			}

			// Handle lazy thunk blocks in `task.race(...)` / `task.all(...)` BEFORE eager evaluation!
			if id.Name == "task" && (x.Method == "race" || x.Method == "all") {
				thunks := make([]*Value, 0, len(x.Args))
				for _, a := range x.Args {
					if blk, isBlk := a.Val.(*ast.BlockExpr); isBlk {
						thunks = append(thunks, &Value{Kind: ValClosure, Closure: &ClosureVal{Body: blk, Env: env}})
					} else {
						av, sig := v.evalExpr(a.Val, env)
						if sig.kind != flowNone {
							return nil, sig
						}
						thunks = append(thunks, av)
					}
				}
				if x.Method == "race" {
					val, sig, _ := v.evalDeterministicRace(thunks, env)
					return val, sig
				}
				val, sig, _ := v.evalTaskAll(thunks, env)
				return val, sig
			}

			// Evaluate arguments
			args := make([]*Value, 0, len(x.Args))
			for _, a := range x.Args {
				av, sig := v.evalExpr(a.Val, env)
				if sig.kind != flowNone {
					return nil, sig
				}
				args = append(args, av)
			}

			// Check active algebraic effect handler FIRST!
			for i := len(env.effFrames) - 1; i >= 0; i-- {
				if env.effFrames[i].handled[id.Name] {
					return v.performEffect(id.Name, x.Method, args, env)
				}
			}

			// Named handler constructor `Clock.Fixed(...)`
			if hd, ok2 := v.handlers[id.Name+"."+x.Method]; ok2 {
				henv := newEnv(env)
				for i, pr := range hd.Params {
					if i < len(args) {
						henv.define(pr.Name, args[i])
					}
				}
				return &Value{Kind: ValHandlerVal, Handler: &HandlerInstance{Kind: "user", Decl: hd, Env: henv}}, signal{}
			}

			// Enum variant constructor `Option.Some(42)`, `Tree.Node(l, r)`
			if _, isEnum := v.enums[id.Name]; isEnum || id.Name == "Option" || id.Name == "Result" {
				return &Value{Kind: ValEnum, Type: id.Name, Variant: x.Method, Elems: args}, signal{}
			}

			// Builtin namespaces (`Vec`, `Map`, `Set`, `task`, `Clock`, `fs`, `str`, `math`, `hash`, `crypto`, `enc`, `json`, `sort`, `rand`, `regex`, ...)
			if val, sig, handled := v.evalStaticNamespace(id.Name, x.Method, args, env); handled {
				return val, sig
			}

			// User module call `mod.fn(...)`
			if targetMod, ok2 := v.modAliases[v.curMod][id.Name]; ok2 {
				if fn, ok3 := v.fns[targetMod+"."+x.Method]; ok3 {
					return v.callFn(fn, args, env)
				}
				// Builtin stdlib module fallback (`std.hash`, `std.crypto`, `std.enc`, ...)
				if strings.HasPrefix(targetMod, "std.") {
					sub := strings.TrimPrefix(targetMod, "std.")
					if val, sig, handled := v.evalStaticNamespace(sub, x.Method, args, env); handled {
						return val, sig
					}
				}
			}
		}
	}

	// 2. Instance method call
	recv, sig := v.evalExpr(x.Receiver, env)
	if sig.kind != flowNone {
		return nil, sig
	}
	args := make([]*Value, 0, len(x.Args))
	for _, a := range x.Args {
		av, asig := v.evalExpr(a.Val, env)
		if asig.kind != flowNone {
			return nil, asig
		}
		args = append(args, av)
	}

	// User-defined struct/enum impl method (including `dyn Trait` dynamic dispatch!)
	if recv.Type != "" {
		if ms, ok := v.methods[recv.Type]; ok {
			if m, ok2 := ms[x.Method]; ok2 {
				allArgs := append([]*Value{recv}, args...)
				return v.callFn(m, allArgs, env)
			}
		}
	}
	// Blanket impl method dispatch!
	for _, ti := range v.blankets {
		if ti.IsBlanket {
			if m, ok := ti.Methods[x.Method]; ok {
				allArgs := append([]*Value{recv}, args...)
				return v.callFn(m, allArgs, env)
			}
		}
	}

	return v.evalInstanceBuiltin(recv, x.Method, args, env)
}

func (v *VM) evalStaticNamespace(ns, method string, args []*Value, env *Env) (*Value, signal, bool) {
	switch ns {
	case "Vec":
		if method == "new" || method == "with_capacity" {
			return &Value{Kind: ValVec, Elems: []*Value{}}, signal{}, true
		}
	case "Map":
		if method == "new" || method == "with_capacity" {
			return &Value{Kind: ValMap, MapData: map[string]*Value{}}, signal{}, true
		}
	case "Set":
		if method == "new" || method == "with_capacity" {
			return &Value{Kind: ValSet, MapData: map[string]*Value{}}, signal{}, true
		}
	case "Deque":
		if method == "new" || method == "with_capacity" {
			return &Value{Kind: ValDeque, Elems: []*Value{}}, signal{}, true
		}
	case "BinaryHeap":
		if method == "new" || method == "with_capacity" {
			return &Value{Kind: ValHeap, Elems: []*Value{}}, signal{}, true
		}
	case "Bytes":
		switch method {
		case "new", "with_capacity":
			return &Value{Kind: ValBytes, Bytes: []byte{}}, signal{}, true
		case "zeroed":
			n := int(args[0].Int)
			return &Value{Kind: ValBytes, Bytes: make([]byte, n)}, signal{}, true
		case "from_str":
			return &Value{Kind: ValBytes, Bytes: []byte(args[0].Str)}, signal{}, true
		}
	case "StringBuilder":
		if method == "new" || method == "with_capacity" {
			return &Value{Kind: ValBuilder, Builder: &strings.Builder{}}, signal{}, true
		}
	case "Arena":
		if method == "new" {
			return &Value{Kind: ValArena, Elems: []*Value{}}, signal{}, true
		}
	case "File":
		if method == "open" || method == "create" {
			path := args[0].Str
			return &Value{Kind: ValFile, Type: "File", Str: path}, signal{}, true
		}
	case "Tx":
		if method == "begin" {
			return &Value{Kind: ValStruct, Type: "Tx", Fields: map[string]*Value{"active": {Kind: ValBool, Bool: true}}}, signal{}, true
		}
	case "Rng":
		if method == "seeded" {
			return &Value{Kind: ValRng, Rng: newXoshiro(uint64(args[0].Int))}, signal{}, true
		}
	case "AtomicI64":
		if method == "new" {
			val := int64(0)
			if len(args) > 0 {
				val = args[0].Int
			}
			return &Value{Kind: ValAtomic, Atom: &val}, signal{}, true
		}
	case "Clock":
		switch method {
		case "now":
			if env.fixedClock != nil {
				return &Value{Kind: ValDuration, Int: *env.fixedClock}, signal{}, true
			}
			if env.simClock != nil {
				return &Value{Kind: ValDuration, Int: env.simClock.nowNs}, signal{}, true
			}
			return &Value{Kind: ValDuration, Int: time.Now().UnixNano()}, signal{}, true
		case "fixed":
			return &Value{Kind: ValHandlerVal, Handler: &HandlerInstance{Kind: "clock_fixed", FixedNs: args[0].Int}}, signal{}, true
		}
	case "task":
		switch method {
		case "deterministic":
			seed := int64(0)
			if len(args) > 0 {
				seed = args[0].Int
			}
			return &Value{Kind: ValHandlerVal, Handler: &HandlerInstance{Kind: "deterministic", Seed: seed}}, signal{}, true
		case "sleep":
			durNs := args[0].Int
			if env.simClock != nil {
				// Perform `Async.sleep` into deterministic discrete-event scheduler if active!
				for i := len(env.effFrames) - 1; i >= 0; i-- {
					if env.effFrames[i].handled["__sim_task"] {
						val, sig := v.performEffect("__sim_task", "sleep", []*Value{{Kind: ValDuration, Int: durNs}}, env)
						return val, sig, true
					}
				}
				env.simClock.nowNs += durNs
				return &Value{Kind: ValUnit}, signal{}, true
			}
			time.Sleep(time.Duration(durNs))
			return &Value{Kind: ValUnit}, signal{}, true
		case "race":
			return v.evalDeterministicRace(args, env)
		case "all":
			return v.evalTaskAll(args, env)
		}
	case "str":
		switch method {
		case "eq":
			return &Value{Kind: ValBool, Bool: args[0].Str == args[1].Str}, signal{}, true
		case "len":
			return &Value{Kind: ValInt, Int: int64(len(args[0].Str))}, signal{}, true
		case "concat":
			return &Value{Kind: ValStr, Str: args[0].Str + args[1].Str}, signal{}, true
		case "contains":
			return &Value{Kind: ValBool, Bool: strings.Contains(args[0].Str, args[1].Str)}, signal{}, true
		case "starts_with":
			return &Value{Kind: ValBool, Bool: strings.HasPrefix(args[0].Str, args[1].Str)}, signal{}, true
		case "ends_with":
			return &Value{Kind: ValBool, Bool: strings.HasSuffix(args[0].Str, args[1].Str)}, signal{}, true
		case "trim":
			return &Value{Kind: ValStr, Str: strings.TrimSpace(args[0].Str)}, signal{}, true
		case "from_i64":
			return &Value{Kind: ValStr, Str: strconv.FormatInt(args[0].Int, 10)}, signal{}, true
		case "from_f64":
			return &Value{Kind: ValStr, Str: strconv.FormatFloat(args[0].Float, 'g', -1, 64)}, signal{}, true
		case "parse_i64_or":
			n, err := strconv.ParseInt(strings.TrimSpace(args[0].Str), 10, 64)
			if err != nil {
				return args[1], signal{}, true
			}
			return &Value{Kind: ValInt, Int: n}, signal{}, true
		case "slice":
			return &Value{Kind: ValStr, Str: args[0].Str[args[1].Int:args[2].Int]}, signal{}, true
		case "byte_at":
			return &Value{Kind: ValInt, Int: int64(args[0].Str[args[1].Int])}, signal{}, true
		}
	case "math":
		switch method {
		case "abs":
			if args[0].Int < 0 {
				return &Value{Kind: ValInt, Int: -args[0].Int}, signal{}, true
			}
			return args[0], signal{}, true
		case "min":
			if args[0].Int < args[1].Int {
				return args[0], signal{}, true
			}
			return args[1], signal{}, true
		case "max":
			if args[0].Int > args[1].Int {
				return args[0], signal{}, true
			}
			return args[1], signal{}, true
		case "clamp":
			x, lo, hi := args[0].Int, args[1].Int, args[2].Int
			if x < lo {
				x = lo
			} else if x > hi {
				x = hi
			}
			return &Value{Kind: ValInt, Int: x}, signal{}, true
		case "gcd":
			a, b := args[0].Int, args[1].Int
			if a < 0 {
				a = -a
			}
			if b < 0 {
				b = -b
			}
			for b != 0 {
				a, b = b, a%b
			}
			return &Value{Kind: ValInt, Int: a}, signal{}, true
		case "popcnt":
			return &Value{Kind: ValInt, Int: int64(bits.OnesCount64(uint64(args[0].Int)))}, signal{}, true
		case "clz":
			return &Value{Kind: ValInt, Int: int64(bits.LeadingZeros64(uint64(args[0].Int)))}, signal{}, true
		case "ctz":
			return &Value{Kind: ValInt, Int: int64(bits.TrailingZeros64(uint64(args[0].Int)))}, signal{}, true
		case "isqrt":
			return &Value{Kind: ValInt, Int: int64(math.Sqrt(float64(args[0].Int)))}, signal{}, true
		case "sqrt":
			return &Value{Kind: ValFloat, Float: math.Sqrt(args[0].Float)}, signal{}, true
		}
	case "sort":
		switch method {
		case "asc":
			el := args[0].Elems
			sort.Slice(el, func(i, j int) bool { return el[i].Int < el[j].Int })
			return &Value{Kind: ValUnit}, signal{}, true
		case "desc":
			el := args[0].Elems
			sort.Slice(el, func(i, j int) bool { return el[i].Int > el[j].Int })
			return &Value{Kind: ValUnit}, signal{}, true
		case "is_sorted":
			el := args[0].Elems
			ok := true
			for i := 1; i < len(el); i++ {
				if el[i].Int < el[i-1].Int {
					ok = false
					break
				}
			}
			return &Value{Kind: ValBool, Bool: ok}, signal{}, true
		}
	case "hash":
		crcTable := crc32.MakeTable(crc32.Castagnoli)
		switch method {
		case "crc32c_str":
			return &Value{Kind: ValInt, Int: int64(crc32.Checksum([]byte(args[0].Str), crcTable))}, signal{}, true
		case "crc32c_bytes":
			return &Value{Kind: ValInt, Int: int64(crc32.Checksum(args[0].Bytes, crcTable))}, signal{}, true
		case "fnv1a_str":
			var h uint64 = 14695981039346656037
			for i := 0; i < len(args[0].Str); i++ {
				h ^= uint64(args[0].Str[i])
				h *= 1099511628211
			}
			return &Value{Kind: ValInt, Int: int64(h)}, signal{}, true
		case "wyhash_u64":
			x := uint64(args[0].Int)
			x ^= x >> 33
			x *= 0xff51afd7ed558ccd
			x ^= x >> 33
			x *= 0xc4ceb9fe1a85ec53
			x ^= x >> 33
			return &Value{Kind: ValInt, Int: int64(x)}, signal{}, true
		}
	case "crypto":
		switch method {
		case "sha256_str":
			sum := sha256.Sum256([]byte(args[0].Str))
			return &Value{Kind: ValStr, Str: hex.EncodeToString(sum[:])}, signal{}, true
		case "sha256_bytes":
			sum := sha256.Sum256(args[0].Bytes)
			return &Value{Kind: ValStr, Str: hex.EncodeToString(sum[:])}, signal{}, true
		case "hmac_sha256_str":
			mac := hmac.New(sha256.New, []byte(args[0].Str))
			mac.Write([]byte(args[1].Str))
			return &Value{Kind: ValStr, Str: hex.EncodeToString(mac.Sum(nil))}, signal{}, true
		case "ct_eq_str":
			eq := subtle.ConstantTimeCompare([]byte(args[0].Str), []byte(args[1].Str)) == 1
			return &Value{Kind: ValBool, Bool: eq}, signal{}, true
		}
	case "enc":
		switch method {
		case "hex_encode_str":
			return &Value{Kind: ValStr, Str: hex.EncodeToString([]byte(args[0].Str))}, signal{}, true
		case "hex_decode":
			b, _ := hex.DecodeString(args[0].Str)
			return &Value{Kind: ValStr, Str: string(b)}, signal{}, true
		case "base64_encode_str":
			return &Value{Kind: ValStr, Str: base64.StdEncoding.EncodeToString([]byte(args[0].Str))}, signal{}, true
		case "base64_decode":
			b, _ := base64.StdEncoding.DecodeString(args[0].Str)
			return &Value{Kind: ValStr, Str: string(b)}, signal{}, true
		case "base64url_encode_str":
			return &Value{Kind: ValStr, Str: base64.RawURLEncoding.EncodeToString([]byte(args[0].Str))}, signal{}, true
		}
	case "json", "JsonDoc":
		switch method {
		case "parse":
			var obj any
			if err := json.Unmarshal([]byte(args[0].Str), &obj); err != nil {
				return &Value{Kind: ValJsonDoc, JsonObj: nil}, signal{}, true
			}
			return &Value{Kind: ValJsonDoc, JsonObj: obj}, signal{}, true
		case "validate":
			return &Value{Kind: ValBool, Bool: json.Valid([]byte(args[0].Str))}, signal{}, true
		case "builder":
			return &Value{Kind: ValJsonBuilder, Builder: &strings.Builder{}}, signal{}, true
		}
	case "regex", "Regex":
		switch method {
		case "compile":
			re, err := regexp.Compile(args[0].Str)
			if err != nil {
				return &Value{Kind: ValRegex, Regex: nil}, signal{}, true
			}
			return &Value{Kind: ValRegex, Regex: re}, signal{}, true
		case "is_match":
			ok, _ := regexp.MatchString(args[0].Str, args[1].Str)
			return &Value{Kind: ValBool, Bool: ok}, signal{}, true
		}
	case "fs":
		switch method {
		case "memory":
			mem := map[string]string{}
			if len(args) > 0 && args[0].Kind == ValMap {
				for k, val := range args[0].MapData {
					mem[k] = val.Str
				}
			}
			return &Value{Kind: ValHandlerVal, Handler: &HandlerInstance{Kind: "fs_memory", MemFS: mem}}, signal{}, true
		case "read_text":
			if env.memFS != nil {
				return &Value{Kind: ValStr, Str: env.memFS[args[0].Str]}, signal{}, true
			}
			b, err := os.ReadFile(args[0].Str)
			if err != nil {
				return &Value{Kind: ValStr, Str: ""}, signal{}, true
			}
			return &Value{Kind: ValStr, Str: string(b)}, signal{}, true
		case "write_text":
			if env.memFS != nil {
				env.memFS[args[0].Str] = args[1].Str
				return &Value{Kind: ValBool, Bool: true}, signal{}, true
			}
			err := os.WriteFile(args[0].Str, []byte(args[1].Str), 0644)
			return &Value{Kind: ValBool, Bool: err == nil}, signal{}, true
		case "exists":
			if env.memFS != nil {
				_, ok := env.memFS[args[0].Str]
				return &Value{Kind: ValBool, Bool: ok}, signal{}, true
			}
			_, err := os.Stat(args[0].Str)
			return &Value{Kind: ValBool, Bool: err == nil}, signal{}, true
		case "path_join":
			return &Value{Kind: ValStr, Str: filepath.Join(args[0].Str, args[1].Str)}, signal{}, true
		case "remove":
			if env.memFS != nil {
				delete(env.memFS, args[0].Str)
				return &Value{Kind: ValBool, Bool: true}, signal{}, true
			}
			return &Value{Kind: ValBool, Bool: os.Remove(args[0].Str) == nil}, signal{}, true
		}
	case "io":
		switch method {
		case "println":
			fmt.Fprintln(v.Stdout, args[0].String())
			return &Value{Kind: ValUnit}, signal{}, true
		case "print":
			fmt.Fprint(v.Stdout, args[0].String())
			return &Value{Kind: ValUnit}, signal{}, true
		case "eprintln":
			fmt.Fprintln(v.Stderr, args[0].String())
			return &Value{Kind: ValUnit}, signal{}, true
		}
	case "time":
		switch method {
		case "now_ns":
			if env.simClock != nil {
				return &Value{Kind: ValInt, Int: env.simClock.nowNs}, signal{}, true
			}
			return &Value{Kind: ValInt, Int: time.Now().UnixNano()}, signal{}, true
		case "unix_ms":
			return &Value{Kind: ValInt, Int: time.Now().UnixMilli()}, signal{}, true
		}
	case "sys":
		switch method {
		case "temp_dir":
			return &Value{Kind: ValStr, Str: os.TempDir()}, signal{}, true
		case "env":
			return &Value{Kind: ValStr, Str: os.Getenv(args[0].Str)}, signal{}, true
		}
	case "test":
		switch method {
		case "assert_eq":
			if !args[0].Equal(args[1]) {
				panic(fmt.Sprintf("assert_eq failed: left=%s != right=%s", args[0].String(), args[1].String()))
			}
			return &Value{Kind: ValUnit}, signal{}, true
		case "assert_ne":
			if args[0].Equal(args[1]) {
				panic(fmt.Sprintf("assert_ne failed: both equal %s", args[0].String()))
			}
			return &Value{Kind: ValUnit}, signal{}, true
		case "assert_true":
			if !args[0].Bool {
				panic("assert_true failed")
			}
			return &Value{Kind: ValUnit}, signal{}, true
		}
	}
	return nil, signal{}, false
}

// evalDeterministicRace runs N closures under a REAL discrete-event virtual-time scheduler!
// Advances virtual clock to the earliest sleeping fiber's wake time, returns the first winner,
// and cleanly cancels all losing fibers (running their LIFO `defer`s!).
func (v *VM) evalDeterministicRace(args []*Value, env *Env) (*Value, signal, bool) {
	if len(args) == 0 {
		return &Value{Kind: ValUnit}, signal{}, true
	}
	type taskState struct {
		reqCh  chan effectRequest
		doneCh chan doneResult
		wakeNs int64
		waitCh chan resumeMsg
		done   bool
	}

	now := int64(0)
	if env.simClock != nil {
		now = env.simClock.nowNs
	}

	tasks := make([]*taskState, len(args))
	for i, arg := range args {
		ts := &taskState{
			reqCh:  make(chan effectRequest),
			doneCh: make(chan doneResult, 1),
			wakeNs: now,
		}
		tasks[i] = ts
		cl := arg.Closure
		tEnv := newEnv(env)
		tEnv.effFrames = append(append([]*effectFrame(nil), env.effFrames...), &effectFrame{
			handled: map[string]bool{"__sim_task": true},
			reqCh:   ts.reqCh,
		})
		go func(c *ClosureVal, ce *Env, st *taskState) {
			defer func() {
				if r := recover(); r != nil {
					st.doneCh <- doneResult{sig: signal{kind: flowThrow, val: &Value{Kind: ValStr, Str: fmt.Sprintf("%v", r)}}}
				}
			}()
			if c == nil {
				st.doneCh <- doneResult{val: &Value{Kind: ValUnit}}
				return
			}
			val, sig := v.callClosure(c, nil, ce)
			st.doneCh <- doneResult{val: val, sig: sig}
		}(cl, tEnv, ts)
	}

	cancelOthers := func(winner int) {
		for j, ts := range tasks {
			if j == winner || ts.done {
				continue
			}
			if ts.waitCh != nil {
				ts.waitCh <- resumeMsg{cancel: true}
			}
			<-ts.doneCh
			ts.done = true
		}
	}

	// Step 1: run each task until it finishes OR suspends on `task.sleep(d)`
	for i, ts := range tasks {
		select {
		case res := <-ts.doneCh:
			ts.done = true
			cancelOthers(i)
			return res.val, res.sig, true
		case req := <-ts.reqCh:
			ts.wakeNs = now + req.args[0].Int
			ts.waitCh = req.resumeCh
		}
	}

	// Step 2: discrete-event loop — pick earliest wakeNs deterministically!
	for {
		best := -1
		for i, ts := range tasks {
			if ts.done {
				continue
			}
			if best == -1 || ts.wakeNs < tasks[best].wakeNs {
				best = i
			}
		}
		if best == -1 {
			return &Value{Kind: ValUnit}, signal{}, true
		}
		ts := tasks[best]
		now = ts.wakeNs
		if env.simClock != nil {
			env.simClock.nowNs = now
		}
		wch := ts.waitCh
		ts.waitCh = nil
		wch <- resumeMsg{val: &Value{Kind: ValUnit}}
		select {
		case res := <-ts.doneCh:
			ts.done = true
			cancelOthers(best)
			return res.val, res.sig, true
		case req := <-ts.reqCh:
			ts.wakeNs = now + req.args[0].Int
			ts.waitCh = req.resumeCh
		}
	}
}

func (v *VM) evalTaskAll(args []*Value, env *Env) (*Value, signal, bool) {
	results := make([]*Value, len(args))
	for i, a := range args {
		val, sig := v.callClosure(a.Closure, nil, env)
		if sig.kind != flowNone {
			return nil, sig, true
		}
		results[i] = val
	}
	return &Value{Kind: ValTuple, Elems: results}, signal{}, true
}

func (v *VM) evalInstanceBuiltin(recv *Value, method string, args []*Value, env *Env) (*Value, signal) {
	switch recv.Kind {
	case ValVec, ValArray:
		switch method {
		case "len":
			return &Value{Kind: ValInt, Int: int64(len(recv.Elems))}, signal{}
		case "is_empty":
			return &Value{Kind: ValBool, Bool: len(recv.Elems) == 0}, signal{}
		case "push":
			recv.Elems = append(recv.Elems, args[0])
			return &Value{Kind: ValUnit}, signal{}
		case "pop":
			if len(recv.Elems) == 0 {
				return &Value{Kind: ValEnum, Type: "Option", Variant: "None"}, signal{}
			}
			last := recv.Elems[len(recv.Elems)-1]
			recv.Elems = recv.Elems[:len(recv.Elems)-1]
			return &Value{Kind: ValEnum, Type: "Option", Variant: "Some", Elems: []*Value{last}}, signal{}
		case "get":
			idx := int(args[0].Int)
			if idx < 0 || idx >= len(recv.Elems) {
				return &Value{Kind: ValEnum, Type: "Option", Variant: "None"}, signal{}
			}
			return &Value{Kind: ValEnum, Type: "Option", Variant: "Some", Elems: []*Value{recv.Elems[idx]}}, signal{}
		case "set":
			recv.Elems[int(args[0].Int)] = args[1]
			return &Value{Kind: ValUnit}, signal{}
		case "clear":
			recv.Elems = recv.Elems[:0]
			return &Value{Kind: ValUnit}, signal{}
		case "reverse":
			for i, j := 0, len(recv.Elems)-1; i < j; i, j = i+1, j-1 {
				recv.Elems[i], recv.Elems[j] = recv.Elems[j], recv.Elems[i]
			}
			return &Value{Kind: ValUnit}, signal{}
		case "iter", "into_iter":
			cp := append([]*Value(nil), recv.Elems...)
			return &Value{Kind: ValIter, Iter: &IterVal{Items: cp}}, signal{}
		case "clone":
			cp := append([]*Value(nil), recv.Elems...)
			return &Value{Kind: ValVec, Elems: cp}, signal{}
		}

	case ValIter:
		switch method {
		case "filter":
			cl := args[0].Closure
			var out []*Value
			for _, it := range recv.Iter.Items {
				res, sig := v.callClosure(cl, []*Value{it}, env)
				if sig.kind != flowNone {
					return nil, sig
				}
				if res.Bool {
					out = append(out, it)
				}
			}
			return &Value{Kind: ValIter, Iter: &IterVal{Items: out}}, signal{}
		case "map":
			cl := args[0].Closure
			out := make([]*Value, 0, len(recv.Iter.Items))
			for _, it := range recv.Iter.Items {
				res, sig := v.callClosure(cl, []*Value{it}, env)
				if sig.kind != flowNone {
					return nil, sig
				}
				out = append(out, res)
			}
			return &Value{Kind: ValIter, Iter: &IterVal{Items: out}}, signal{}
		case "take":
			n := int(args[0].Int)
			if n > len(recv.Iter.Items) {
				n = len(recv.Iter.Items)
			}
			return &Value{Kind: ValIter, Iter: &IterVal{Items: recv.Iter.Items[:n]}}, signal{}
		case "skip":
			n := int(args[0].Int)
			if n > len(recv.Iter.Items) {
				n = len(recv.Iter.Items)
			}
			return &Value{Kind: ValIter, Iter: &IterVal{Items: recv.Iter.Items[n:]}}, signal{}
		case "collect":
			return &Value{Kind: ValVec, Elems: append([]*Value(nil), recv.Iter.Items...)}, signal{}
		case "count":
			return &Value{Kind: ValInt, Int: int64(len(recv.Iter.Items))}, signal{}
		case "sum":
			var s int64
			for _, it := range recv.Iter.Items {
				s += it.Int
			}
			return &Value{Kind: ValInt, Int: s}, signal{}
		case "fold":
			acc := args[0]
			cl := args[1].Closure
			for _, it := range recv.Iter.Items {
				var sig signal
				acc, sig = v.callClosure(cl, []*Value{acc, it}, env)
				if sig.kind != flowNone {
					return nil, sig
				}
			}
			return acc, signal{}
		}

	case ValMap:
		switch method {
		case "len":
			return &Value{Kind: ValInt, Int: int64(len(recv.MapData))}, signal{}
		case "is_empty":
			return &Value{Kind: ValBool, Bool: len(recv.MapData) == 0}, signal{}
		case "insert":
			k := args[0].String()
			if _, ok := recv.MapData[k]; !ok {
				recv.MapKeys = append(recv.MapKeys, k)
			}
			recv.MapData[k] = args[1]
			return &Value{Kind: ValUnit}, signal{}
		case "contains":
			_, ok := recv.MapData[args[0].String()]
			return &Value{Kind: ValBool, Bool: ok}, signal{}
		case "get":
			if val, ok := recv.MapData[args[0].String()]; ok {
				return &Value{Kind: ValEnum, Type: "Option", Variant: "Some", Elems: []*Value{val}}, signal{}
			}
			return &Value{Kind: ValEnum, Type: "Option", Variant: "None"}, signal{}
		case "get_or":
			if val, ok := recv.MapData[args[0].String()]; ok {
				return val, signal{}
			}
			return args[1], signal{}
		case "remove":
			k := args[0].String()
			if val, ok := recv.MapData[k]; ok {
				delete(recv.MapData, k)
				return &Value{Kind: ValEnum, Type: "Option", Variant: "Some", Elems: []*Value{val}}, signal{}
			}
			return &Value{Kind: ValEnum, Type: "Option", Variant: "None"}, signal{}
		case "clear":
			recv.MapData = map[string]*Value{}
			recv.MapKeys = nil
			return &Value{Kind: ValUnit}, signal{}
		}

	case ValSet:
		switch method {
		case "len":
			return &Value{Kind: ValInt, Int: int64(len(recv.MapData))}, signal{}
		case "insert":
			recv.MapData[args[0].String()] = args[0]
			return &Value{Kind: ValUnit}, signal{}
		case "contains":
			_, ok := recv.MapData[args[0].String()]
			return &Value{Kind: ValBool, Bool: ok}, signal{}
		case "remove":
			delete(recv.MapData, args[0].String())
			return &Value{Kind: ValUnit}, signal{}
		}

	case ValDeque:
		switch method {
		case "len":
			return &Value{Kind: ValInt, Int: int64(len(recv.Elems))}, signal{}
		case "push_back":
			recv.Elems = append(recv.Elems, args[0])
			return &Value{Kind: ValUnit}, signal{}
		case "push_front":
			recv.Elems = append([]*Value{args[0]}, recv.Elems...)
			return &Value{Kind: ValUnit}, signal{}
		case "pop_front":
			first := recv.Elems[0]
			recv.Elems = recv.Elems[1:]
			return first, signal{}
		case "pop_back":
			last := recv.Elems[len(recv.Elems)-1]
			recv.Elems = recv.Elems[:len(recv.Elems)-1]
			return last, signal{}
		}

	case ValHeap:
		h := maxIntHeap(recv.Elems)
		switch method {
		case "len":
			return &Value{Kind: ValInt, Int: int64(len(recv.Elems))}, signal{}
		case "push":
			heap.Push(&h, args[0])
			recv.Elems = h
			return &Value{Kind: ValUnit}, signal{}
		case "pop":
			top := heap.Pop(&h).(*Value)
			recv.Elems = h
			return top, signal{}
		case "peek":
			return recv.Elems[0], signal{}
		}

	case ValBytes:
		switch method {
		case "len":
			return &Value{Kind: ValInt, Int: int64(len(recv.Bytes))}, signal{}
		case "push", "push_byte":
			recv.Bytes = append(recv.Bytes, byte(args[0].Int))
			return &Value{Kind: ValUnit}, signal{}
		case "push_str":
			recv.Bytes = append(recv.Bytes, args[0].Str...)
			return &Value{Kind: ValUnit}, signal{}
		case "push_u32_le":
			var buf [4]byte
			binary.LittleEndian.PutUint32(buf[:], uint32(args[0].Int))
			recv.Bytes = append(recv.Bytes, buf[:]...)
			return &Value{Kind: ValUnit}, signal{}
		case "read_u32_le":
			off := int(args[0].Int)
			return &Value{Kind: ValInt, Int: int64(binary.LittleEndian.Uint32(recv.Bytes[off : off+4]))}, signal{}
		case "to_str":
			return &Value{Kind: ValStr, Str: string(recv.Bytes)}, signal{}
		}

	case ValBuilder:
		switch method {
		case "len":
			return &Value{Kind: ValInt, Int: int64(recv.Builder.Len())}, signal{}
		case "push_str":
			recv.Builder.WriteString(args[0].Str)
			return &Value{Kind: ValUnit}, signal{}
		case "push_i64":
			recv.Builder.WriteString(strconv.FormatInt(args[0].Int, 10))
			return &Value{Kind: ValUnit}, signal{}
		case "push_byte":
			recv.Builder.WriteByte(byte(args[0].Int))
			return &Value{Kind: ValUnit}, signal{}
		case "finish", "to_str":
			return &Value{Kind: ValStr, Str: recv.Builder.String()}, signal{}
		case "clear":
			recv.Builder.Reset()
			return &Value{Kind: ValUnit}, signal{}
		}

	case ValStr:
		switch method {
		case "len":
			return &Value{Kind: ValInt, Int: int64(len(recv.Str))}, signal{}
		case "is_empty":
			return &Value{Kind: ValBool, Bool: len(recv.Str) == 0}, signal{}
		case "trim":
			return &Value{Kind: ValStr, Str: strings.TrimSpace(recv.Str)}, signal{}
		case "to_lower":
			return &Value{Kind: ValStr, Str: strings.ToLower(recv.Str)}, signal{}
		case "to_upper":
			return &Value{Kind: ValStr, Str: strings.ToUpper(recv.Str)}, signal{}
		case "contains":
			return &Value{Kind: ValBool, Bool: strings.Contains(recv.Str, args[0].Str)}, signal{}
		case "starts_with":
			return &Value{Kind: ValBool, Bool: strings.HasPrefix(recv.Str, args[0].Str)}, signal{}
		case "ends_with":
			return &Value{Kind: ValBool, Bool: strings.HasSuffix(recv.Str, args[0].Str)}, signal{}
		case "replace":
			return &Value{Kind: ValStr, Str: strings.ReplaceAll(recv.Str, args[0].Str, args[1].Str)}, signal{}
		case "slice":
			return &Value{Kind: ValStr, Str: recv.Str[args[0].Int:args[1].Int]}, signal{}
		case "repeat":
			return &Value{Kind: ValStr, Str: strings.Repeat(recv.Str, int(args[0].Int))}, signal{}
		case "split":
			parts := strings.Split(recv.Str, args[0].Str)
			el := make([]*Value, len(parts))
			for i, p := range parts {
				el[i] = &Value{Kind: ValStr, Str: p}
			}
			return &Value{Kind: ValVec, Elems: el}, signal{}
		case "lines":
			parts := strings.Split(recv.Str, "\n")
			el := make([]*Value, len(parts))
			for i, p := range parts {
				el[i] = &Value{Kind: ValStr, Str: p}
			}
			return &Value{Kind: ValVec, Elems: el}, signal{}
		case "parse_i64_or":
			n, err := strconv.ParseInt(strings.TrimSpace(recv.Str), 10, 64)
			if err != nil {
				return args[0], signal{}
			}
			return &Value{Kind: ValInt, Int: n}, signal{}
		case "to_owned":
			return &Value{Kind: ValStr, Str: recv.Str}, signal{}
		}

	case ValArena:
		if method == "alloc" && len(args) == 1 {
			recv.Elems = append(recv.Elems, args[0])
			return args[0], signal{}
		}

	case ValFile:
		switch method {
		case "write_all":
			if env.memFS != nil {
				env.memFS[recv.Str] = args[0].Str
			} else {
				_ = os.WriteFile(recv.Str, []byte(args[0].Str), 0644)
			}
			return &Value{Kind: ValUnit}, signal{}
		case "read_all":
			if env.memFS != nil {
				return &Value{Kind: ValStr, Str: env.memFS[recv.Str]}, signal{}
			}
			b, _ := os.ReadFile(recv.Str)
			return &Value{Kind: ValStr, Str: string(b)}, signal{}
		case "close":
			return &Value{Kind: ValUnit}, signal{}
		}

	case ValJsonDoc:
		switch method {
		case "is_valid":
			return &Value{Kind: ValBool, Bool: recv.JsonObj != nil}, signal{}
		case "get_i64":
			if m, ok := recv.JsonObj.(map[string]any); ok {
				if f, ok2 := m[args[0].Str].(float64); ok2 {
					return &Value{Kind: ValInt, Int: int64(f)}, signal{}
				}
			}
			return &Value{Kind: ValInt, Int: 0}, signal{}
		case "get_str":
			if m, ok := recv.JsonObj.(map[string]any); ok {
				if s, ok2 := m[args[0].Str].(string); ok2 {
					return &Value{Kind: ValStr, Str: s}, signal{}
				}
			}
			return &Value{Kind: ValStr, Str: ""}, signal{}
		case "get_bool":
			if m, ok := recv.JsonObj.(map[string]any); ok {
				if b, ok2 := m[args[0].Str].(bool); ok2 {
					return &Value{Kind: ValBool, Bool: b}, signal{}
				}
			}
			return &Value{Kind: ValBool, Bool: false}, signal{}
		case "has_key":
			if m, ok := recv.JsonObj.(map[string]any); ok {
				_, exists := m[args[0].Str]
				return &Value{Kind: ValBool, Bool: exists}, signal{}
			}
			return &Value{Kind: ValBool, Bool: false}, signal{}
		}

	case ValRegex:
		switch method {
		case "is_valid":
			return &Value{Kind: ValBool, Bool: recv.Regex != nil}, signal{}
		case "is_match":
			return &Value{Kind: ValBool, Bool: recv.Regex != nil && recv.Regex.MatchString(args[0].Str)}, signal{}
		case "find":
			if recv.Regex == nil {
				return &Value{Kind: ValStr, Str: ""}, signal{}
			}
			return &Value{Kind: ValStr, Str: recv.Regex.FindString(args[0].Str)}, signal{}
		case "replace_all":
			if recv.Regex == nil {
				return args[0], signal{}
			}
			return &Value{Kind: ValStr, Str: recv.Regex.ReplaceAllString(args[0].Str, args[1].Str)}, signal{}
		}

	case ValUiNode:
		switch method {
		case "child_count":
			return &Value{Kind: ValInt, Int: int64(len(recv.Ui.Children))}, signal{}
		case "diff_count":
			return &Value{Kind: ValInt, Int: int64(diffUiNodes(recv.Ui, args[0].Ui))}, signal{}
		case "to_html":
			return &Value{Kind: ValStr, Str: renderUiHTML(recv.Ui)}, signal{}
		}

	case ValRng:
		switch method {
		case "next_i64":
			return &Value{Kind: ValInt, Int: int64(recv.Rng.next())}, signal{}
		case "range":
			lo, hi := args[0].Int, args[1].Int
			span := uint64(hi - lo)
			return &Value{Kind: ValInt, Int: lo + int64(recv.Rng.next()%span)}, signal{}
		}

	case ValAtomic:
		switch method {
		case "load":
			return &Value{Kind: ValInt, Int: atomic.LoadInt64(recv.Atom)}, signal{}
		case "store":
			atomic.StoreInt64(recv.Atom, args[0].Int)
			return &Value{Kind: ValUnit}, signal{}
		case "fetch_add":
			old := atomic.AddInt64(recv.Atom, args[0].Int) - args[0].Int
			return &Value{Kind: ValInt, Int: old}, signal{}
		case "cas":
			ok := atomic.CompareAndSwapInt64(recv.Atom, args[0].Int, args[1].Int)
			return &Value{Kind: ValBool, Bool: ok}, signal{}
		}

	case ValEnum:
		if recv.Type == "Option" {
			switch method {
			case "is_some":
				return &Value{Kind: ValBool, Bool: recv.Variant == "Some"}, signal{}
			case "is_none":
				return &Value{Kind: ValBool, Bool: recv.Variant == "None"}, signal{}
			case "unwrap":
				if recv.Variant == "Some" && len(recv.Elems) > 0 {
					return recv.Elems[0], signal{}
				}
				panic("called unwrap() on Option.None")
			case "unwrap_or":
				if recv.Variant == "Some" && len(recv.Elems) > 0 {
					return recv.Elems[0], signal{}
				}
				return args[0], signal{}
			}
		}
		if recv.Type == "Result" {
			switch method {
			case "is_ok":
				return &Value{Kind: ValBool, Bool: recv.Variant == "Ok"}, signal{}
			case "is_err":
				return &Value{Kind: ValBool, Bool: recv.Variant == "Err"}, signal{}
			case "unwrap":
				if recv.Variant == "Ok" && len(recv.Elems) > 0 {
					return recv.Elems[0], signal{}
				}
				panic("called unwrap() on Result.Err")
			case "unwrap_or":
				if recv.Variant == "Ok" && len(recv.Elems) > 0 {
					return recv.Elems[0], signal{}
				}
				return args[0], signal{}
			}
		}

	case ValInt:
		switch method {
		case "to_str":
			return &Value{Kind: ValStr, Str: strconv.FormatInt(recv.Int, 10)}, signal{}
		case "wrapping_add":
			return &Value{Kind: ValInt, Int: recv.Int + args[0].Int}, signal{}
		case "abs":
			if recv.Int < 0 {
				return &Value{Kind: ValInt, Int: -recv.Int}, signal{}
			}
			return recv, signal{}
		}
	}
	return &Value{Kind: ValUnit}, signal{}
}

// ---------------------------------------------------------------------------
// Unified View DSL Evaluation (Auto-XSS HTML + Retained Diffable UI Trees)
// ---------------------------------------------------------------------------

var htmlVoidSet = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

func (v *VM) evalHtmlView(nodes []ast.ViewNode, env *Env) (*Value, signal) {
	var sb strings.Builder
	if sig := v.renderHtmlNodes(&sb, nodes, env); sig.kind != flowNone {
		return nil, sig
	}
	return &Value{Kind: ValStr, Str: sb.String()}, signal{}
}

func (v *VM) renderHtmlNodes(sb *strings.Builder, nodes []ast.ViewNode, env *Env) signal {
	for _, n := range nodes {
		switch n.Kind {
		case ast.ViewText:
			val, sig := v.evalExpr(n.Expr, env)
			if sig.kind != flowNone {
				return sig
			}
			sb.WriteString(html.EscapeString(val.String()))
		case ast.ViewExprNode:
			val, sig := v.evalExpr(n.Expr, env)
			if sig.kind != flowNone {
				return sig
			}
			sb.WriteString(html.EscapeString(val.String()))
		case ast.ViewIf:
			cv, sig := v.evalExpr(n.Expr, env)
			if sig.kind != flowNone {
				return sig
			}
			if cv.Bool {
				if s := v.renderHtmlNodes(sb, n.Children, env); s.kind != flowNone {
					return s
				}
			} else if len(n.ElseBody) > 0 {
				if s := v.renderHtmlNodes(sb, n.ElseBody, env); s.kind != flowNone {
					return s
				}
			}
		case ast.ViewFor:
			iv, sig := v.evalExpr(n.Expr, env)
			if sig.kind != flowNone {
				return sig
			}
			var items []*Value
			if iv.Kind == ValVec || iv.Kind == ValArray {
				items = iv.Elems
			} else if iv.Kind == ValRange {
				for i := iv.Range.Start; i < iv.Range.End; i++ {
					items = append(items, &Value{Kind: ValInt, Int: i})
				}
			}
			for _, it := range items {
				sub := newEnv(env)
				sub.define(n.LoopVar, it)
				if s := v.renderHtmlNodes(sb, n.Children, sub); s.kind != flowNone {
					return s
				}
			}
		case ast.ViewElem:
			tag := n.Tag
			if tag == "island" {
				tag = "ichor-island"
			}
			sb.WriteByte('<')
			sb.WriteString(tag)
			if n.ID != "" {
				fmt.Fprintf(sb, ` id="%s"`, html.EscapeString(n.ID))
			}
			if len(n.Classes) > 0 {
				fmt.Fprintf(sb, ` class="%s"`, html.EscapeString(strings.Join(n.Classes, " ")))
			}
			for _, a := range n.Attrs {
				aname := a.Name
				if n.Tag == "island" && (aname == "name" || aname == "wasm" || aname == "trigger") {
					aname = "data-" + aname
				}
				if a.Value == nil {
					fmt.Fprintf(sb, " %s", aname)
				} else {
					av, sig := v.evalExpr(a.Value, env)
					if sig.kind != flowNone {
						return sig
					}
					fmt.Fprintf(sb, ` %s="%s"`, aname, html.EscapeString(av.String()))
				}
			}
			sb.WriteByte('>')
			if !htmlVoidSet[tag] {
				if s := v.renderHtmlNodes(sb, n.Children, env); s.kind != flowNone {
					return s
				}
				fmt.Fprintf(sb, "</%s>", tag)
			}
		}
	}
	return signal{}
}

func (v *VM) evalUiView(nodes []ast.ViewNode, env *Env) (*Value, signal) {
	built, sig := v.buildUiNodes(nodes, env)
	if sig.kind != flowNone {
		return nil, sig
	}
	if len(built) == 1 {
		return &Value{Kind: ValUiNode, Ui: built[0]}, signal{}
	}
	return &Value{Kind: ValUiNode, Ui: &UiNodeVal{Tag: "Fragment", Children: built}}, signal{}
}

func (v *VM) buildUiNodes(nodes []ast.ViewNode, env *Env) ([]*UiNodeVal, signal) {
	var out []*UiNodeVal
	for _, n := range nodes {
		switch n.Kind {
		case ast.ViewText, ast.ViewExprNode:
			val, sig := v.evalExpr(n.Expr, env)
			if sig.kind != flowNone {
				return nil, sig
			}
			out = append(out, &UiNodeVal{Tag: "#text", Text: val.String()})
		case ast.ViewIf:
			cv, sig := v.evalExpr(n.Expr, env)
			if sig.kind != flowNone {
				return nil, sig
			}
			branch := n.ElseBody
			if cv.Bool {
				branch = n.Children
			}
			ch, s := v.buildUiNodes(branch, env)
			if s.kind != flowNone {
				return nil, s
			}
			out = append(out, ch...)
		case ast.ViewFor:
			iv, sig := v.evalExpr(n.Expr, env)
			if sig.kind != flowNone {
				return nil, sig
			}
			for _, it := range iv.Elems {
				sub := newEnv(env)
				sub.define(n.LoopVar, it)
				ch, s := v.buildUiNodes(n.Children, sub)
				if s.kind != flowNone {
					return nil, s
				}
				out = append(out, ch...)
			}
		case ast.ViewElem:
			un := &UiNodeVal{
				Tag:     n.Tag,
				ID:      n.ID,
				Classes: append([]string(nil), n.Classes...),
				Attrs:   map[string]string{},
			}
			for _, a := range n.Attrs {
				if a.Value == nil {
					un.Attrs[a.Name] = "true"
				} else {
					av, sig := v.evalExpr(a.Value, env)
					if sig.kind != flowNone {
						return nil, sig
					}
					un.Attrs[a.Name] = av.String()
				}
			}
			ch, s := v.buildUiNodes(n.Children, env)
			if s.kind != flowNone {
				return nil, s
			}
			un.Children = ch
			out = append(out, un)
		}
	}
	return out, signal{}
}

func diffUiNodes(a, b *UiNodeVal) int {
	if a == nil && b == nil {
		return 0
	}
	if a == nil || b == nil {
		return 1
	}
	diffs := 0
	if a.Tag != b.Tag || a.ID != b.ID || a.Text != b.Text {
		diffs++
	}
	for k, va := range a.Attrs {
		if b.Attrs[k] != va {
			diffs++
		}
	}
	for k := range b.Attrs {
		if _, ok := a.Attrs[k]; !ok {
			diffs++
		}
	}
	maxLen := len(a.Children)
	if len(b.Children) > maxLen {
		maxLen = len(b.Children)
	}
	for i := 0; i < maxLen; i++ {
		var ca, cb *UiNodeVal
		if i < len(a.Children) {
			ca = a.Children[i]
		}
		if i < len(b.Children) {
			cb = b.Children[i]
		}
		diffs += diffUiNodes(ca, cb)
	}
	return diffs
}

func renderUiHTML(u *UiNodeVal) string {
	if u == nil {
		return ""
	}
	if u.Tag == "#text" {
		return html.EscapeString(u.Text)
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "<%s", u.Tag)
	if u.ID != "" {
		fmt.Fprintf(&sb, ` id="%s"`, html.EscapeString(u.ID))
	}
	if len(u.Classes) > 0 {
		fmt.Fprintf(&sb, ` class="%s"`, html.EscapeString(strings.Join(u.Classes, " ")))
	}
	for k, val := range u.Attrs {
		fmt.Fprintf(&sb, ` %s="%s"`, k, html.EscapeString(val))
	}
	sb.WriteByte('>')
	for _, ch := range u.Children {
		sb.WriteString(renderUiHTML(ch))
	}
	fmt.Fprintf(&sb, "</%s>", u.Tag)
	return sb.String()
}
