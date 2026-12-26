# SPDX-License-Identifier: Apache-2.0
# Copyright Noble Factor. All rights reserved.

# generate.star - Generate receivers and actions from provider structs
#
# Reads a provider struct's methods via goast.methods(), then calls
# goast.render() to produce the provider's announcement, the names of its
# actions, and the tests of both.
#
# The Provider struct carries directives:
#
# // +devlore:surface=script|workflow names the one surface that a provider reaches
# // +devlore:placement=promoted puts its methods at the root of the namespace
#
# Methods carry directives:
#
# // +devlore:defaults param=value,... marks params as optional with defaults
# // +devlore:claim=name,... states the guarantees that a method makes
# // +devlore:property makes a getter read like an attribute
#
# Planners link by convention, not directive: a package type named
# <MethodName>Planner is the method's planner, emitted into the method's
# announcement metadata.
#
# Generated files live in gen/ subpackage with provider import alias. The names of
# the actions live in the provider's own package.

# The package that declares ActivationRecord.
OP_PACKAGE = "github.com/NobleFactor/devlore-cli/pkg/op"

# Infrastructure methods excluded from code generation -- not starlark-facing. Pack/Unpack are the op.Packer /
# op.Unpacker content-transport seam (graph document content section), dispatched by the framework only.
SKIP_METHODS = [
    "Attr",
    "AttrNames",
    "Freeze",
    "Hash",
    "Pack",
    "ResolveAttr",
    "String",
    "Truth",
    "Type",
    "Unpack",
]

# Local templates shipped with this extension (loaded from templates/ dir).
LOCAL_TEMPLATES = {
    "provider": "provider.gen.go.template",
    "receiver_type_test": "receiver_type.gen_test.go.template",
    "module_test": "module.gen_test.go.template",
    "action_test": "action.gen_test.go.template",
    "resource": "resource.gen.go.template",
    "action_names": "action_names.gen.go.template",
    "dependent_type": "dependent_type.gen.go.template",
}

# Primitive Go types — return types NOT in this set are considered custom.
PRIMITIVE_RETURNS = [
    "string", "bool", "int", "int64", "[]byte", "[]string",
    "error", "(error)",
    "(string, error)", "(bool, error)", "(int, error)", "(int64, error)",
    "([]byte, error)", "([]string, error)",
]

# Allowlist of Starlark types a typed constructor may declare as a resource source — the exported
# go.starlark.net/starlark data types plus the starlark.Value interface. A constraint member outside this set (a Go
# primitive, a provider type) is not registered as a byType source key. Assumes the conventional unaliased `starlark`
# import qualifier.
STARLARK_SOURCE_TYPES = [
    "starlark.NoneType",
    "starlark.Bool",
    "starlark.Int",
    "starlark.Float",
    "starlark.String",
    "starlark.Bytes",
    "*starlark.List",
    "starlark.Tuple",
    "*starlark.Dict",
    "*starlark.Set",
    "*starlark.Function",
    "*starlark.Builtin",
    "starlark.Value",
]

def load_template(name, ext_dir):
    """Load template content by name from the extension's templates/ directory."""
    if name not in LOCAL_TEMPLATES:
        fail("unknown template: " + name)
    path = file.join(ext_dir, "templates", LOCAL_TEMPLATES[name])
    return file.read_text(path)

def to_snake(name):
    """Convert CamelCase to snake_case."""
    result = []
    for i in range(len(name)):
        ch = name[i]
        if ch.isupper():
            if i > 0:
                prev = name[i - 1]
                if prev.islower():
                    result.append("_")
                elif prev.isupper() and i + 1 < len(name) and name[i + 1].islower():
                    result.append("_")
            result.append(ch.lower())
        else:
            result.append(ch)
    return "".join(result)

# =============================================================================
# Directive Parsing
# =============================================================================


def struct_surface(path):
    """Extract the +devlore:surface directive from the Provider struct's doc comment.

    A provider reaches BOTH surfaces by default. Two do not, and they are opposites:

      +devlore:surface=workflow  flow -- its methods ARE the workflow combinators and mean nothing outside one
      +devlore:surface=script    plan -- there is no scenario for planning the planner

    The value is a LIST: surface is a bit field, and a provider reaches one or more. Returns a list of
    surface names, or [] for the default (both). Which METHODS of a reaching provider are admitted by a
    given runtime is a separate question, answered per-runtime from their claims.
    """
    doc = goast.type_doc(path)
    for line in doc.split("\n"):
        line = line.strip().lstrip("/").strip()
        if "+devlore:surface=" in line:
            idx = line.index("+devlore:surface=")
            raw = line[idx + len("+devlore:surface="):].strip()
            values = [v.strip() for v in raw.split("|")]
            for value in values:
                if value in ["script", "workflow"]:
                    continue
                fail("invalid +devlore:surface value %r on Provider struct (valid: script, workflow; omit for both)" %
                     value)
            return values
    return []

def struct_placement(path):
    """Extract the +devlore:placement directive from the Provider struct's doc comment.

    Placement is a VALUE, not a flag set: a name is promoted or qualified, never both.

      +devlore:placement=promoted  methods surface at the namespace root of every surface the provider
                                   reaches, unqualified -- note() in a script AND plan.note() in a workflow

    ONE VALUE, EVERY SURFACE, and deliberately: there is nothing a provider could mean by asking to be
    promoted on one surface and qualified on the other. A name is promoted because it reads better without
    its qualifier, and that is as true of a workflow as of a script.

    Returns "promoted" or "qualified", defaulting to "qualified" when no directive is found.
    """
    doc = goast.type_doc(path)
    for line in doc.split("\n"):
        line = line.strip().lstrip("/").strip()
        if "+devlore:placement=" in line:
            idx = line.index("+devlore:placement=")
            value = line[idx + len("+devlore:placement="):].strip()
            if value not in ["promoted", "qualified"]:
                fail("invalid +devlore:placement value %r on Provider struct (valid: promoted, qualified)" % value)
            return value
    return "qualified"

def parse_defaults(doc, method_name):
    """Parse +devlore:defaults from a method doc comment.

    Returns a dict of param_name → default_value_string, or empty dict.
    Example: '+devlore:defaults gitignore=true'
    → {"gitignore": "true"}

    Syntactic validation (each violation aborts codegen via fail):
      - every pair must contain '='
      - the parameter name (left side) must be non-empty
      - no parameter name may appear more than once

    An empty value (e.g., 'name=') is permitted — it marks the parameter as
    optional with no concrete default, equivalent to writing 'name?' in the
    wire token. compute_param_names_list collapses this case.

    Semantic validation (cross-checked against the method's parameter list)
    happens in build_method_descriptors after the params dict is built.
    """
    result = {}
    for line in doc.split("\n"):
        line = line.strip().lstrip("/").strip()
        if "+devlore:defaults " in line:
            idx = line.index("+devlore:defaults ")
            pairs = line[idx + len("+devlore:defaults "):].strip()
            for pair in pairs.split(","):
                pair = pair.strip()
                if "=" not in pair:
                    fail("method %s: +devlore:defaults pair %r missing '='" % (method_name, pair))
                k, v = pair.split("=", 1)
                k = k.strip()
                v = v.strip()
                if k == "":
                    fail("method %s: +devlore:defaults pair %r has empty parameter name" % (method_name, pair))
                if k in result:
                    fail("method %s: +devlore:defaults specifies %r more than once" % (method_name, k))
                result[k] = v
    return result

KNOWN_CLAIMS = ["deterministic", "idempotent", "sandboxed"]

def parse_claims(doc, method_name):
    """Parse +devlore:claim= from a method doc comment.

    +devlore:claim=a, b, c states the guarantees a method makes, comma-separated on one line, following the
    +devlore:defaults precedent. Returns the claim names sorted, so a regenerated file never churns on the order
    the author happened to write them in. An absent directive claims nothing, which is the fail-closed default.

    Syntactic validation (each violation aborts codegen via fail):
      - the directive may appear at most once per method
      - it must name at least one claim
      - every claim must be one of KNOWN_CLAIMS
      - no claim may appear twice
    """
    claims = []
    seen = {}
    declared = False
    for line in doc.split("\n"):
        line = line.strip().lstrip("/").strip()
        if not line.startswith("+devlore:claim"):
            continue
        if not line.startswith("+devlore:claim="):
            fail("method %s: +devlore:claim takes an '=' and a comma-separated claim list (got %r)" %
                 (method_name, line))
        if declared:
            fail("method %s: +devlore:claim appears more than once; name every claim on one line" % method_name)
        declared = True
        body = line[len("+devlore:claim="):].strip()
        if body == "":
            fail("method %s: +devlore:claim= names no claim" % method_name)
        for claim in body.split(","):
            claim = claim.strip()
            if claim == "":
                fail("method %s: +devlore:claim has an empty entry in %r" % (method_name, body))
            if claim not in KNOWN_CLAIMS:
                fail("method %s: unknown claim %r; known claims are %s" % (method_name, claim, ", ".join(KNOWN_CLAIMS)))
            if claim in seen:
                fail("method %s: +devlore:claim names %r more than once" % (method_name, claim))
            seen[claim] = True
            claims.append(claim)
    return sorted(claims)

def claims_expression(claims):
    """Render a claim name list as the Go bit-set expression for op.MethodMetadata.Claims.

    Returns "" for the empty set, so the caller can omit the field entirely rather than emitting a zero value.
    """
    if not claims:
        return ""
    terms = []
    for claim in claims:
        terms.append("op.Claim" + claim[0].upper() + claim[1:])
    return "|".join(terms)

def parse_property(doc, method_name):
    """Parse +devlore:property from a method doc comment.

    +devlore:property is a bare presence flag marking a zero-arg, value-returning getter for eager property
    projection (op.ModifierProperty): starlark attribute access invokes the getter and yields its result rather than
    returning a callable builtin. Returns True when the flag is present, False otherwise. The directive takes no
    value or arguments.
    """
    found = False
    for line in doc.split("\n"):
        line = line.strip().lstrip("/").strip()
        if line == "+devlore:property":
            found = True
        elif line.startswith("+devlore:property"):
            fail("method %s: +devlore:property is a bare flag and takes no value or arguments (got %r)" %
                 (method_name, line))
    return found

# =============================================================================
# Type Graph Helpers
# =============================================================================

def is_custom_return(returns):
    """Check if a method return type is a custom type (not a primitive).

    For '(*Sources, error)', returns 'Sources'.
    For '(string, error)', returns ''.
    """
    if returns in PRIMITIVE_RETURNS:
        return ""
    # Strip parens and error suffix: '(*Sources, error)' → '*Sources'
    r = returns
    if r.startswith("(") and r.endswith(")"):
        r = r[1:-1]
    if r.endswith(", error"):
        r = r[:-len(", error")]
    r = r.strip()
    # Strip pointer: '*Sources' → 'Sources'
    if r.startswith("*"):
        return r[1:]
    return ""

def package_imports(path):
    """Map each Go file below path to its imports, which have a path and an alias."""
    return {f.path: f.imports for f in goast.deps(path).files}

def names_type(spelling, package, name, imports):
    """Report whether spelling, in a file with these imports, is the type called name of the given package.

    A file can give an import another name, and a dot import puts the type into the file's own scope.
    """
    for imp in imports:
        if imp.path != package:
            continue
        qualifier = imp.alias or package.split("/")[-1]
        if spelling == (name if qualifier == "." else qualifier + "." + name):
            return True
    return False

def takes_activation_first(method, imports):
    """Report whether the method's first parameter is an *op.ActivationRecord."""
    if len(method.params) == 0 or not method.params[0].type.startswith("*"):
        return False
    return names_type(method.params[0].type[1:], OP_PACKAGE, "ActivationRecord", imports[method.file])

def caller_params(method, imports):
    """Return the parameters that a caller gives: all but a leading *op.ActivationRecord.

    [op.Method.Invoke] fills it in, and the remaining parameters align with the names that a caller gives. So neither
    the announce map nor the starlark-facing surface lists it.
    """
    return method.params[1:] if takes_activation_first(method, imports) else method.params

def refuse_context_params(methods, type_name, imports):
    """Fail if a method takes a context.Context: pkg/op doesn't fill it in, and a caller can't give one."""
    for m in methods:
        for p in m.params:
            if names_type(p.type.lstrip("*[]."), "context", "Context", imports[m.file]):
                fail("%s.%s takes a context.Context: take *op.ActivationRecord first, which has the context" %
                     (type_name, m.name))

def validate_activation_floor(methods, type_name, imports):
    """Fail unless each compensable action and each Compensate* companion takes *op.ActivationRecord first.

    A compensable action has a *Receipt or an *op.RecoveryStack among its returns: it claims production and commits
    receipts through the activation's Unit. The recovery machinery dispatches its companion with an activation in hand.
    Every other method may take one.

    The check runs over the UNFILTERED method list, because the starlark surface leaves the companions out. pkg/op has
    the same rule at registration (op.NewMethod and the compensating-action index), for hand-announced types.
    """
    for m in methods:
        if not m.name[0].isupper():
            continue  # unexported helpers are not announced surface
        if takes_activation_first(m, imports):
            continue
        if m.name.startswith("Compensate"):
            fail("compensating action %s.%s must take *op.ActivationRecord first" % (type_name, m.name))
        if _returns_compensator(m.returns) and "error" in m.returns:
            fail("compensable action %s.%s returns %s, so it must take *op.ActivationRecord first" %
                 (type_name, m.name, m.returns))

def validate_action_name_consts(path, provider, const_names):
    """Fail if an action-name const would collide with a package-level identifier in the provider package.

    The consts live in the package ROOT (action_names.gen.go), so each shares the package's identifier namespace.
    A package-level func or struct type with the same name as an action method is a Go redeclaration error. Detect
    it here and fail loudly with a clear message rather than emit uncompilable code (the compiler is the backstop
    for the rarer cases goast does not surface — non-struct type decls, package-level vars/consts).
    """
    package_level = {}
    for f in goast.funcs(path, ""):
        package_level[f.name] = "func"
    for s in goast.structs(path):
        package_level[s.name] = "type"
    for name in const_names:
        if name not in package_level:
            continue
        fail("action-name const %r collides with package-level %s %r in %s -- rename one to avoid a Go redeclaration" %
             (name, package_level[name], name, provider))

def _returns_compensator(returns):
    """Report whether the return tuple carries a compensator (an exact *Receipt or *RecoveryStack token).

    Exact token matching, not substring: `*ReceiptSpec` is a receipt INPUT specification, not a compensator.
    """
    for token in returns.strip("()").split(","):
        t = token.strip()
        if t == "*Receipt" or t == "*op.RecoveryStack" or t.endswith(".Receipt") or t.endswith(".RecoveryStack"):
            return True
    return False

def filter_methods(methods, include_list):
    """Filter methods down to the user-facing public surface.

    Excludes:
      - unexported methods (lowercase first letter)
      - framework methods listed in SKIP_METHODS
      - Compensate<Name> companions (discovered by reflection at runtime)
      - <Name>Planned companions (discovered by reflection at runtime)

    Compensate and Planned companions are not registered as standalone
    starlark-callable actions. They are attached to their forward method
    by methodFromReflectedMethod in pkg/op/receiver_type.go via naming-
    convention reflection lookup.
    """
    filtered = []
    all_names = {}
    for m in methods:
        all_names[m.name] = True

    for m in methods:
        if m.name[0].islower():
            continue
        if m.name in SKIP_METHODS:
            continue
        if m.name.startswith("Compensate"):
            continue
        if m.name.endswith("Planned"):
            continue
        if include_list and m.name not in include_list:
            continue
        filtered.append(m)
    return filtered, all_names

def build_method_descriptors(methods, all_names, defaults_map, planner_map, imports):
    """Build method descriptor dicts from filtered method list.

    defaults_map: method_name → {param_name: default_value}
    planner_map: method_name → planner type name (Go identifier); missing key means default planner
    imports: Go file → its imports, from package_imports
    """
    descriptors = []
    for m in methods:
        method_defaults = defaults_map.get(m.name, {})
        method_planner = planner_map.get(m.name, "")
        compensable = ("Compensate" + m.name) in all_names
        pure = "error" not in m.returns

        params = []
        for p in caller_params(m, imports):
            default_val = method_defaults.get(p.name, "")
            is_variadic = p.variadic or (p.name == "args" and p.type.startswith("[]"))
            is_kwargs = p.name == "kwargs" and p.type.startswith("map[string]")
            # Variadic and **kwargs params are inherently optional — the caller may always omit positional
            # overflow or extra keyword args. Mirroring the runtime invariant in pkg/op/parameter.go where
            # parseParameterToken sets Parameter.Optional for these forms unconditionally.
            is_optional = is_variadic or is_kwargs or (p.name in method_defaults)
            params.append({
                "name": p.name,
                "type": p.type,
                "variadic": is_variadic,
                "kwargs": is_kwargs,
                "doc": p.doc,
                "optional": is_optional,
                "default": default_val,
            })

        # Semantic validation of +devlore:defaults against this method's parameter list. Every name in
        # method_defaults must correspond to a real param on this method, and that param must not be variadic or
        # **kwargs (Q7 grammar — defaults bind only to named scalar params). The runtime parser
        # (pkg/op/parameter.go:parseParameterToken) repeats these checks as the contract gate, but failing here
        # surfaces the error at make build time with a precise file/method context.
        params_by_name = {p["name"]: p for p in params}
        for default_name in method_defaults:
            target = params_by_name.get(default_name)
            if target == None:
                fail(
                    "method %s: +devlore:defaults names %r but the method has no such parameter" %
                    (m.name, default_name),
                )
            if target.get("variadic"):
                fail("method %s: +devlore:defaults cannot apply to variadic parameter %r" % (m.name, default_name))
            if target.get("kwargs"):
                fail("method %s: +devlore:defaults cannot apply to **kwargs parameter %r" % (m.name, default_name))

        # +devlore:property marks a zero-arg, value-returning getter for eager property projection
        # (op.ModifierProperty): starlark attribute access invokes the getter and yields its result rather than a
        # callable builtin. Opt-in by design — an untagged zero-arg method stays callable. Validate the directive
        # against the signature the generator can see (arity and return shape); side-effect freedom is the author's
        # assertion.
        is_property = parse_property(m.doc, m.name)
        if is_property:
            if len(params) != 0:
                fail("method %s: +devlore:property is only valid on a zero-arg method" % m.name)
            # returnTypeString renders "" for an action, "error" for an error-only fallible action, and the bare
            # value type otherwise. Only a value-returning method (function or fallible function) can be a property.
            if m.returns == "" or m.returns == "error":
                fail("method %s: +devlore:property requires a value-returning method, but it returns %r" %
                     (m.name, m.returns))

        # +devlore:claim= states the guarantees the method makes. Only the shape-checkable rule lands here: a
        # method returning a receipt or a recovery stack mutates by construction, so it can never be
        # deterministic. Whether a deterministic claim is TRUE is the call-graph check's job, not this one.
        claims = parse_claims(m.doc, m.name)
        if "deterministic" in claims:
            if "Receipt" in m.returns or "RecoveryStack" in m.returns:
                fail("method %s: claims deterministic but returns %r, which mutates by construction" %
                     (m.name, m.returns))

        desc = {
            "name": m.name,
            "returns": m.returns,
            "claims": claims,
            "claims_expr": claims_expression(claims),
            "doc": m.doc,
            "params": params,
            "compensable": compensable,
            "pure": pure,
            "property": is_property,
            "planner": method_planner,
            "file": m.file,
            "line": m.line,
        }
        descriptors.append(desc)
    return descriptors

def collect_type_graph(path, provider_methods, structs_by_name, provider_struct_name):
    """Walk the type graph starting from Provider methods.

    `provider_struct_name` is the provider's own Go struct (e.g. "Provider"); it is seeded into `seen` so the
    property-tag struct scan below never pulls the provider into the dependent-type path — the provider is emitted by
    AnnounceProvider, and a +devlore:property method on it (config.Get) must not also be announced as a value type.

    Returns the names of the dependent types: they have methods of their own, so each needs an announcement.
    """
    # Find custom return types from Provider methods
    custom_returns = []
    for desc in provider_methods:
        type_name = is_custom_return(desc["returns"])
        if type_name:
            custom_returns.append(type_name)

    dependent_types = []
    seen = {provider_struct_name: True}

    def walk_return_type(type_name):
        if type_name in seen:
            return
        seen[type_name] = True

        # Resource types are handled by the resource template path, not dependent_type.
        if type_name == "Resource":
            return

        # Check if this type has methods (→ dependent type with HasAttrs wrapper)
        type_methods = goast.methods(path, receiver_type=type_name)
        has_methods = False
        for m in type_methods:
            if m.name[0].isupper() and m.name not in SKIP_METHODS:
                has_methods = True
                break

        if has_methods:
            dependent_types.append(type_name)
            # Walk this type's methods for further custom returns
            filtered, _ = filter_methods(type_methods, [])
            for m in filtered:
                sub_type = is_custom_return(m.returns)
                if sub_type:
                    walk_return_type(sub_type)

    for t in custom_returns:
        walk_return_type(t)

    # Reach structs the return-walk cannot see — e.g. a Decl implementer surfaced only through an interface-typed
    # field (SourceFile.Decls is []Decl), so no method return points at it. The codegen upside is the
    # +devlore:property tag: a struct carrying one needs its Modifiers emitted, so codegen it regardless of
    # reachability. Types already reached by the walk are in `seen` and skipped.
    for struct_name in structs_by_name:
        if struct_name in seen:
            continue
        for m in goast.methods(path, receiver_type=struct_name):
            if parse_property(m.doc, m.name):
                walk_return_type(struct_name)
                break

    return dependent_types

# =============================================================================
# Resource Detection
# =============================================================================

def detect_resources(path):
    """Detect every Resource type in the package, paired with its constructor.

    A Resource type is identified by its public constructor: any function in the package whose
    signature is `func(*op.RuntimeEnvironment, any) (*T, error)` or `(T, error)` declares T as
    a Resource. The constructor IS the public contract — embedding chains can be transitive
    (e.g., mem.Function embeds mem.Resource which embeds op.ResourceBase) and structural-only
    detection misses those; constructor-signature detection catches every type the package
    publicly exposes as a Resource.

    Returns a list of (struct_name, constructor_name, source_types) triples — one entry per detected Resource;
    source_types is the unambiguous Go source types the resource's typed constructor declares (empty when none).
    Returns the empty list if no matching constructors are found. Fails if multiple constructors
    return the same type.
    """
    funcs = goast.funcs(path)

    results = []
    seen_types = {}
    source_types = {}
    for fn in funcs:
        # A typed constructor (one with type parameters) declares the resource's Go source types via its type set.
        if fn.type_params and fn.name and fn.name[0].isupper():
            produced = _return_type_name(fn)
            if produced:
                for st in _source_types(fn):
                    existing = source_types.get(produced, [])
                    if st not in existing:
                        source_types[produced] = existing + [st]
        type_name = _resource_return_type(fn)
        if not type_name:
            continue
        if type_name in seen_types:
            fail(
                "multiple constructors found for Resource type %s: %s and %s" %
                (type_name, seen_types[type_name], fn.name),
            )
        seen_types[type_name] = fn.name
        results.append((type_name, fn.name))
    return [(type_name, constructor_name, source_types.get(type_name, [])) for type_name, constructor_name in results]

def _resource_return_type(fn):
    """Return the Resource type name fn constructs, or "" if fn isn't a Resource constructor.

    A Resource constructor is an *exported* `func(*op.RuntimeEnvironment, any) (*T, error)` or `(T, error)`.
    Unexported helpers (e.g., `buildCandidate`) that share the same signature are excluded —
    only the package's public contract counts. Returns the bare type name T (no leading `*`).
    """
    if not fn.name or not fn.name[0].isupper():
        return ""
    if len(fn.params) != 2:
        return ""
    if fn.params[0].type != "*op.RuntimeEnvironment":
        return ""
    if fn.params[1].type not in ["any", "interface{}"]:
        return ""

    # A constructor may return the package's resource INTERFACE rather than a pointer to the concrete
    # type it constructs. The permissive claim does: an unasserted claim is satisfied by whatever entry
    # already stands for its identity, which may be a different kind, so the constructor cannot promise
    # a pointer to its own type. Every constructor in the tree returns `*T`, so a non-pointer return is
    # exactly that case — derive T from the constructor's name, which every provider already spells
    # `Discover<T>` / `New<T>`.
    if not fn.returns.startswith("(*"):
        for prefix in ["Discover", "New"]:
            if fn.name.startswith(prefix) and len(fn.name) > len(prefix):
                return fn.name[len(prefix):]

    return _return_type_name(fn)

def _return_type_name(fn):
    """Return the bare type T from a `(*T, error)` or `(T, error)` return signature, or "" otherwise."""
    ret = fn.returns
    if not ret.startswith("(") or not ret.endswith(", error)"):
        return ""
    inner = ret[1:-len(", error)")]
    if inner.startswith("*"):
        inner = inner[1:]
    return inner

def _source_types(fn):
    """Return the Starlark source types fn's type-parameter constraint declares.

    fn is a typed constructor (has type parameters) returning (*T, error); its type-set members are the Go source
    types it constructs from. Only members in STARLARK_SOURCE_TYPES (the go.starlark.net/starlark data types plus
    starlark.Value) become byType source keys; a member outside the allowlist — a Go primitive like string — stays
    target-driven.
    """
    result = []
    for tp in fn.type_params:
        for member in tp.constraint:
            if member not in STARLARK_SOURCE_TYPES:
                continue
            if member not in result:
                result.append(member)
    return result

def _source_type_qualifier(source_type):
    """Return the package qualifier of a source type (e.g. *starlark.Function -> starlark), or "" if built-in."""
    t = source_type
    if t.startswith("*"):
        t = t[1:]
    if "." not in t:
        return ""
    return t.split(".")[0]

def _resolve_import(deps, qualifier):
    """Return the import path whose package qualifier (alias, else last path segment) matches qualifier, or ""."""
    for f in deps.files:
        for imp in f.imports:
            q = imp.alias if imp.alias else imp.path.split("/")[-1]
            if q == qualifier:
                return imp.path
    return ""

def _source_imports(path, source_types):
    """Resolve the import paths the source types reference (e.g. *starlark.Function -> go.starlark.net/starlark).

    Built-in source types (no package qualifier) need none. Returns a sorted, de-duplicated list of import paths.
    """
    if not source_types:
        return []
    deps = goast.deps(path)
    imports = {}
    for st in source_types:
        qualifier = _source_type_qualifier(st)
        if not qualifier:
            continue
        resolved = _resolve_import(deps, qualifier)
        if resolved:
            imports[resolved] = True
    return sorted(imports.keys())

def resource_implementation_name(path, struct_name):
    """Return the receiver type whose methods a Resource of struct_name actually dispatches through.

    A SEALED resource is an exported interface over an unexported struct, so the exported name has no
    receiver methods at all — an interface cannot declare one. Dispatch reflects on the struct, so the
    metadata must describe the struct; deriving it from the interface silently yields none, and every stage
    downstream accepts that quietly (nil metadata is legal, the announced method set is simply empty).

    Naming makes the resolution deterministic rather than a guess: the interface takes the provider's
    headline name, the implementation takes its lowercase form (sealed-provider-resources.md, ruling 3).

    Emptiness is the test, not a type query: only an interface has zero receiver methods, and a struct with
    none has nothing to describe either way — so falling back is correct for both.

    Parameters:
      - path:        the package path.
      - struct_name: the announced Resource type name (e.g., "Resource", "Function").

    Returns:
      the receiver type name to inspect.
    """
    if goast.methods(path, receiver_type=struct_name):
        return struct_name

    implementation = struct_name[0].lower() + struct_name[1:]
    if goast.methods(path, receiver_type=implementation):
        return implementation

    return struct_name

def detect_resource_params(path, struct_name, imports):
    """Detect parameterized methods on the named Resource type.

    Finds exported methods that take parameters and return (T) or (T, error). Methods returning only error
    are excluded (not useful as Starlark callables). Methods with unnamed parameters (_) are excluded
    (cannot be called by name from Starlark).

    Inspects the IMPLEMENTATION rather than the announced name — see [resource_implementation_name]. For an
    unsealed resource the two are the same type and nothing changes.

    Parameters:
      - path:        the package path.
      - struct_name: the announced Resource type name (e.g., "Resource", "Function").
      - imports:     Go file → its imports, from package_imports.

    Returns:
      list of {"name": GoName, "params": [snake_name, ...]} dicts, or [] if none found.
    """
    methods = goast.methods(path, receiver_type=resource_implementation_name(path, struct_name))
    result = []
    for m in methods:
        if m.name[0].islower():
            continue
        if m.name in SKIP_METHODS:
            continue
        if not m.params:
            continue
        # Reject error-only returns.
        if m.returns in ["error", "(error)"]:
            continue
        # Accept (T) or (T, error) returns only.
        ret = m.returns
        if ret.startswith("(") and ret.endswith(")"):
            inner = ret[1:-1]
            parts = [p.strip() for p in inner.split(",")]
            if len(parts) > 2:
                continue
            if len(parts) == 2 and parts[1] != "error":
                continue
        # Skip methods with unnamed parameters.
        has_unnamed = False
        param_names = []
        for p in caller_params(m, imports):
            if p.name == "_" or not p.name:
                has_unnamed = True
                break
            param_names.append(to_snake(p.name))
        if has_unnamed:
            continue
        refuse_context_params([m], struct_name, imports)
        result.append({"name": m.name, "params": param_names})
    return result

# =============================================================================
# Generation: Gen/ Mode
# =============================================================================

def compute_provider_import(path):
    """Compute the Go import path for the provider package.

    Uses goast.deps() to get the module path, then finds go.mod to compute
    the relative package path.
    """
    deps = goast.deps(path)
    module_path = deps.module_path

    if not module_path:
        fail("could not detect Go module path for " + path)

    # Walk up from path to find go.mod directory
    go_mod_dir = ""
    dir = path
    for _ in range(20):  # safety limit
        if file.exists(file.join(dir, "go.mod")):
            go_mod_dir = dir
            break
        parent = file.parent(dir)
        if parent == dir:
            break
        dir = parent

    if not go_mod_dir:
        fail("could not find go.mod for " + path)

    # Compute relative path from go.mod dir to the provider package.
    if go_mod_dir == "." or go_mod_dir == "":
        rel = path
    elif path.startswith(go_mod_dir + "/"):
        rel = path[len(go_mod_dir) + 1:]
    elif path == go_mod_dir:
        rel = ""
    else:
        fail("provider path %s is not under module root %s" % (path, go_mod_dir))

    if rel:
        return module_path + "/" + rel
    return module_path

def render_provider(command, path, provider, struct_short, struct_name, surfaces, placement, provider_descriptors,
                    imports):
    """Render a provider's files, walking its type graph. Returns each file's name and text."""

    output = {}
    pkg = provider
    provider_import = compute_provider_import(path)
    note("Provider import: " + provider_import)

    # -------------------------------------------------------------------------
    # Require ProviderBase embedding
    # -------------------------------------------------------------------------
    embeds_provider_base = False
    structs = goast.structs(path)
    for s in structs:
        if s.name == "Provider":
            for f in s.fields:
                if f.embedded and f.type == "op.ProviderBase":
                    embeds_provider_base = True
    if not embeds_provider_base:
        fail("Provider struct must embed op.ProviderBase")

    # -------------------------------------------------------------------------
    # Parse defaults directives from method docs; link planners by convention
    # -------------------------------------------------------------------------
    structs = goast.structs(path)
    structs_by_name = {}
    for s in structs:
        structs_by_name[s.name] = s

    # Build defaults_map and planner_map for Provider methods. Planners link by
    # convention: a package type named <MethodName>Planner is the method's
    # planner — no directive.
    defaults_map = {}
    planner_map = {}
    for desc in provider_descriptors:
        method_defaults = parse_defaults(desc["doc"], desc["name"])
        if method_defaults:
            defaults_map[desc["name"]] = method_defaults
        planner_name = desc["name"] + "Planner"
        if planner_name in structs_by_name:
            planner_map[desc["name"]] = planner_name

    # -------------------------------------------------------------------------
    # Walk type graph to find dependent types
    # -------------------------------------------------------------------------
    dependent_types = collect_type_graph(path, provider_descriptors, structs_by_name, struct_name)
    note("Dependent types: " + str(dependent_types))

    # -------------------------------------------------------------------------
    # Build dependent type method descriptors
    # -------------------------------------------------------------------------
    dependent_descriptors = {}
    for type_name in dependent_types:
        type_methods = goast.methods(path, receiver_type=type_name)
        filtered, dep_all_names = filter_methods(type_methods, [])
        refuse_context_params(filtered, type_name, imports)

        # Parse defaults for dependent type methods
        dep_defaults = {}
        for m in filtered:
            md = parse_defaults(m.doc, m.name)
            if md:
                dep_defaults[m.name] = md

        descs = build_method_descriptors(filtered, dep_all_names, dep_defaults, {}, imports)
        dependent_descriptors[type_name] = descs

    # -------------------------------------------------------------------------
    # Re-build Provider method descriptors with defaults and planners applied
    # -------------------------------------------------------------------------
    all_methods_raw = goast.methods(path, receiver_type=struct_name)
    refuse_context_params([m for m in all_methods_raw if m.name[0].isupper()], struct_name, imports)
    validate_activation_floor(all_methods_raw, struct_name, imports)
    filtered_raw, all_names_raw = filter_methods(all_methods_raw, [])
    provider_method_descs = build_method_descriptors(filtered_raw, all_names_raw, defaults_map, planner_map, imports)

    # Data struct returns are handled by WrapReceiver's auto-bridging via
    # classifyReturn → marshalReflect → marshalStruct. No converter annotation needed.

    # -------------------------------------------------------------------------
    # Generate: Provider announcement (gen/provider.gen.go)
    # -------------------------------------------------------------------------
    provider_desc = {
        "package": pkg,
        "provider": provider,
        "struct_name": struct_short,
        "provider_import": provider_import,
        "methods": provider_method_descs,
        "surfaces": surfaces,
        "placement": placement,
    }

    render_file(command, "provider", provider_desc, "gen/provider.gen.go",
                struct_short, len(provider_method_descs), output)

    # Generate receiver type tests (always — type descriptor exists for all providers).
    render_file(command, "receiver_type_test", provider_desc, "gen/receiver_type.gen_test.go",
                struct_short, len(provider_method_descs), output)

    # Generate script-surface tests (starlark module protocol).
    if len(surfaces) == 0 or "script" in surfaces:
        render_file(command, "module_test", provider_desc, "gen/module.gen_test.go",
                    struct_short, len(provider_method_descs), output)

    # Generate workflow-surface tests (action wrappers — dry-run, compensable, undo).
    if len(surfaces) == 0 or "workflow" in surfaces:
        render_file(command, "action_test", provider_desc, "gen/action.gen_test.go",
                    struct_short, len(provider_method_descs), output)

    # Generate action-name consts (step 32) into the PACKAGE ROOT — one op.ActionName per plan-mode action, so
    # callers write plan.Plan(file.WriteText, …) instead of a string literal. Gated on the same surface that gives
    # a provider actions; the collision guard fails loudly if a const name shadows a package-level identifier.
    if len(surfaces) == 0 or "workflow" in surfaces:
        action_const_names = [d["name"] for d in provider_method_descs]
        validate_action_name_consts(path, provider, action_const_names)
        render_file(command, "action_names", provider_desc, "action_names.gen.go",
                    struct_short, len(provider_method_descs), output)

    # -------------------------------------------------------------------------
    # Dependent type receivers (gen/<type_snake>.gen.go)
    # -------------------------------------------------------------------------
    for type_name in dependent_types:
        type_snake = to_snake(type_name)
        dep_descs = dependent_descriptors.get(type_name, [])
        dep_desc = {
            "package": pkg,
            "provider": provider,
            "provider_import": provider_import,
            "provider_type_prefix": "provider.",
            "type_name": type_name,
            "starlark_name": type_snake,
            "methods": dep_descs,
        }
        dep_filename = "gen/" + type_snake + ".gen.go"
        render_file(command, "dependent_type", dep_desc, dep_filename,
                    type_name, len(dep_descs), output)

    render_resources(command, path, provider, provider_import, detect_resources(path), imports, output)
    return output

def render_resources(command, path, provider, provider_import, resources, imports, output):
    """Render one file per Resource type, named after it: Resource becomes gen/resource.gen.go."""
    for struct_name, constructor_name, source_types in resources:
        resource_desc = {
            "package": provider,
            "provider": provider,
            "provider_import": provider_import,
            "provider_type_prefix": "provider.",
            "struct_name": struct_name,
            "constructor_name": constructor_name,
            "resource_params": detect_resource_params(path, struct_name, imports),
            "source_types": source_types,
            "source_imports": _source_imports(path, source_types),
        }
        render_file(command, "resource", resource_desc, "gen/" + to_snake(struct_name) + ".gen.go",
                    struct_name, 1, output)

# =============================================================================
# Pre-computation Helpers for goast.render()
# =============================================================================

def compute_provider_type_prefix(desc):
    """Return 'provider.' for gen/ subpackage mode, '' for same-package."""
    if desc.get("provider_import", ""):
        return "provider."
    return ""

def compute_param_names_list(method):
    """Pre-compute the quoted, comma-separated parameter name list for a method.

    Token grammar emitted to the runtime:
      ("**" | "*")? name ("?" ("=" defaultExpr)?)?

    Branch order: kwargs > variadic > default > optional. A param with both
    "default" and "optional" set takes the default branch — "?=value"
    already encodes optional via the "?". The runtime parses these tokens
    in pkg/op/parameter.go:parseParameterToken.

    A "default" value is emitted inline only when the param's Go type is
    one of the runtime-supported defaultable kinds (bool, int*, uint*,
    float*, string, or a named type whose underlying is one of these).
    Composite types (slice, map, pointer, interface, channel, function)
    fall through to the "?" branch — the runtime's parseDefaultExpression
    cannot parse a literal text against them, and historically these
    directives carry markers like "nil" / "[]" that mean "use Go zero
    value" rather than a real default.
    """
    parts = []
    for p in method.get("params", []):
        name = to_snake(p["name"])
        default = p.get("default", "")
        if p.get("kwargs"):
            name = "**" + name
        elif p.get("variadic"):
            name = "*" + name
        elif default.startswith("{{") and default.endswith("}}"):
            # Deferred-default expression — evaluated at slot-fill via op.DeferredDefault. Bypass the
            # is_simple_defaultable_type filter (the runtime evaluator handles any target type via
            # op.Convert at slot-fill, not parseDefaultExpression's reflect.Kind dispatch). Emit the
            # literal {{ ... }} text verbatim, Go-string-escaped for embedding in the announce-map's
            # Go source string literal.
            escaped = default.replace("\\", "\\\\").replace("\"", "\\\"")
            name += "?=" + escaped
        elif default == "nil":
            # The nil marker means "optional; an absent slot fills with the Go zero value" — for EVERY
            # type, not only the composite kinds is_simple_defaultable_type screens: the runtime cannot
            # parse the literal "nil" against any kind, and an absent optional slot zeroes at fill
            # (op.Convert step 0). Named struct params (e.g. op.OrderingEdge) land here.
            name += "?"
        elif default and is_simple_defaultable_type(p.get("type", "")):
            # Go-string-escape the default expression: backslash first (so subsequent escapes don't double-back),
            # then double-quote. Preserves literal quotes from directives like `severity="warning"` when the
            # token is embedded in a Go source string literal.
            escaped = default.replace("\\", "\\\\").replace("\"", "\\\"")
            name += "?=" + escaped
        elif default or p.get("optional"):
            name += "?"
        parts.append('"' + name + '"')
    return ", ".join(parts)

def is_simple_defaultable_type(go_type):
    """Return True if go_type is structurally suitable for parseDefaultExpression.

    The runtime helper at pkg/op/parameter.go:parseDefaultExpression dispatches
    by reflect.Kind across bool / int* / uint* / float* / string. Composite
    Go types (slice, map, pointer, interface, channel, function, builtin
    "any") are not defaultable from a literal text token; codegen drops them
    to the optional-only "?" form rather than emitting "?=value" the runtime
    cannot parse.
    """
    if go_type.startswith("[]"):
        return False
    if go_type.startswith("map["):
        return False
    if go_type.startswith("*"):
        return False
    if go_type.startswith("chan"):
        return False
    if go_type.startswith("func"):
        return False
    if go_type == "interface{}" or go_type == "any":
        return False
    return True

def prepare_render_data(descriptor, template_name):
    """Prepare a descriptor dict for goast.render().

    Pre-computes template function values and adds derived fields.
    Returns render_data.
    """
    # Shallow copy to avoid mutating the original
    desc = dict(descriptor)

    # Pre-compute provider type prefix
    desc["provider_type_prefix"] = compute_provider_type_prefix(desc)

    # Pre-compute descriptor fields for provider template
    if template_name == "provider":
        # Which surfaces a provider REACHES, not how its methods are invoked. Every provider reaches both
        # unless it declares otherwise, because a workflow accepts anything with an action signature and
        # script membership is decided per METHOD, per runtime, from the claims -- never per provider. The two
        # exceptions are opposites: flow is workflow-only, plan is script-only.
        surfaces = desc.get("surfaces", [])
        placement = desc.get("placement", "qualified")

        reaches_script = len(surfaces) == 0 or "script" in surfaces
        reaches_workflow = len(surfaces) == 0 or "workflow" in surfaces

        # Surfaces is a bit field -- one or more, joined. Placement is a value -- exactly one.
        surface_terms = []
        if reaches_script:
            surface_terms.append("op.SurfaceScript")
        if reaches_workflow:
            surface_terms.append("op.SurfaceWorkflow")

        placement_term = "op.PlacementPromoted" if placement == "promoted" else "op.PlacementQualified"

        desc["flags"] = "op.NewProviderFlags(%s, %s)" % ("|".join(surface_terms), placement_term)

    # Add derived fields to each method. Sort by name first so the emitted op.MethodMetadata map is deterministic:
    # Go map iteration order is randomized, so without a stable sort the generated *.gen.go reshuffle on every run.
    methods = sorted(desc.get("methods", []), key = lambda m: m["name"])
    enriched = []
    for m in methods:
        md = dict(m)
        md["snake_name"] = to_snake(m["name"])
        md["param_names_list"] = compute_param_names_list(m)

        # The metadata literal carries ParameterNames plus zero or more optional fields. Collecting them as
        # rendered lines keeps the template at two branches -- compact when there are none, expanded when there
        # are -- instead of one branch per combination of Claims, Modifiers, and Planner.
        extras = []
        if md.get("claims_expr"):
            extras.append("Claims:         " + md["claims_expr"] + ",")
        if md.get("property"):
            extras.append("Modifiers:      op.ModifierProperty,")
        if md.get("planner"):
            extras.append("Planner:        reflect.TypeFor[provider." + md["planner"] + "](),")
        md["metadata_extras"] = extras

        enriched.append(md)
    desc["methods"] = enriched

    return desc

def render_file(command, template_name, descriptor, filename, label, method_count, output):
    """Render one file from a template and a descriptor into output, which maps each file's name to its text."""
    note("Generating %s for %s (%d items)..." % (template_name, label, method_count))
    template_content = load_template(template_name, command.extension.dir)

    # Pre-compute template values and render via goast.render()
    render_data = prepare_render_data(descriptor, template_name)
    output[filename] = goast.render(template=template_content, data=render_data)

def write_output(path, output, dry_run):
    """Write the rendered files below path, then delete the generated files there that this run didn't render.

    Every file is rendered before the first one is written, so a provider with an error in it keeps the files it has.
    One that loses a surface, a resource or a returned type no longer renders the file for it, and Go would go on
    compiling the old one. Handwritten files stay, in the gen folder too: only *.gen.go and *.gen_test.go are deleted.
    A file that is right already isn't written again, because star keeps a copy of each file that it replaces.
    """
    for filename, code in output.items():
        out_path = path + "/" + filename
        if file.exists(out_path) and file.read_text(out_path) == code:
            note("Unchanged: " + out_path)
            continue
        if dry_run:
            note("would write " + out_path)
            continue
        out_dir = file.parent(out_path)
        if not file.exists(out_dir):
            file.mkdir(out_dir, mode = 0o755)
        file.write_text(out_path, code, mode = 0o644)
        succeed("Wrote " + out_path)

    for pattern in ["*.gen.go", "*.gen_test.go", "gen/*.gen.go", "gen/*.gen_test.go"]:
        for entry in file.glob(path + "/" + pattern, include_gitignored = True):
            filename = pattern[:pattern.rindex("*")] + file.name(entry.source_path.abs())
            if filename in output:
                continue
            if dry_run:
                note("would delete " + path + "/" + filename)
                continue
            file.remove(entry)
            succeed("Deleted " + path + "/" + filename)

# =============================================================================
# Entry Point
# =============================================================================

def run(command, ctx):
    """Generate receivers and actions from a provider struct."""

    # -------------------------------------------------------------------------
    # Validate required arguments
    # -------------------------------------------------------------------------
    path = ctx.args.get("source", "").rstrip("/")
    if not path:
        fail("the provider's package is required: star devlore actions generate <source>")

    # All providers use the same struct name
    struct_name = "Provider"

    provider = path.split("/")[-1]
    imports = package_imports(path)

    # -------------------------------------------------------------------------
    # Discover Provider methods (may be absent for resource-only packages)
    # -------------------------------------------------------------------------
    methods = goast.methods(path, receiver_type=struct_name)

    if len(methods) == 0:
        # No Provider struct — check for Resource structs before failing.
        resources = detect_resources(path)
        if not resources:
            fail("no Provider struct and no Resource struct in " + path)

        output = {}
        render_resources(command, path, provider, compute_provider_import(path), resources, imports, output)
        write_output(path, output, ctx.dry_run)
        succeed("Done. Generated %d file(s) for %s" % (len(output), provider))
        return

    filtered, all_method_names = filter_methods(methods, [])
    if len(filtered) == 0:
        fail("no eligible methods after filtering for " + struct_name)

    note("Found " + str(len(filtered)) + " methods for " + struct_name)

    # -------------------------------------------------------------------------
    # Derive names, surfaces, and placement from struct directives
    # -------------------------------------------------------------------------
    struct_short = provider.title()
    surfaces = struct_surface(path)
    placement = struct_placement(path)

    note("Provider surfaces: " + ("|".join(surfaces) if surfaces else "script|workflow"))
    note("Provider placement: " + placement)

    # -------------------------------------------------------------------------
    # Build basic method descriptors (without defaults applied)
    # -------------------------------------------------------------------------
    all_descriptors = []

    for m in filtered:
        params = []
        for p in caller_params(m, imports):
            # Infer *args from variadic (...T) or slice ([]T) params.
            # Infer **kwargs from map[string]any params.
            is_variadic = p.variadic or (p.type.startswith("[]") and not p.type.startswith("[]byte"))
            is_kwargs = p.type == "map[string]any"
            params.append({
                "name": p.name,
                "type": p.type,
                "variadic": is_variadic,
                "kwargs": is_kwargs,
                "doc": p.doc,
            })
        compensable = ("Compensate" + m.name) in all_method_names
        pure = "error" not in m.returns

        desc = {
            "name": m.name,
            "returns": m.returns,
            "doc": m.doc,
            "params": params,
            "compensable": compensable,
            "pure": pure,
            "file": m.file,
            "line": m.line,
        }
        all_descriptors.append(desc)

    # -------------------------------------------------------------------------
    # Render the provider's files, then write them
    # -------------------------------------------------------------------------
    output = render_provider(command, path, provider, struct_short, struct_name, surfaces, placement, all_descriptors,
                             imports)
    write_output(path, output, ctx.dry_run)
    succeed("Done. Generated %d file(s) for %s" % (len(output), struct_short))
