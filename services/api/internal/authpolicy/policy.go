// Package authpolicy reads the auth level each RPC declares in the proto
// and makes it available as data the server can enforce.
//
// Until now `career.v1.auth` has been documentation. 158 methods declare
// a level, nothing reads the declaration, and enforcement is ~90
// hand-written gate calls in the handlers, one per handler that
// remembered. That is the same shape as the Docker/UFW gap found on
// 2026-10-08: a control that is written down, reads as protection, and
// is not applied.
//
// This package is S2 of docs/sprint-auth-interceptor.md. It builds the
// map and refuses to let the server start with a gap in it. It does not
// enforce anything; the interceptor that consumes this arrives in S3,
// deliberately separately, so that the map can be wrong in a way that is
// loud at boot rather than wrong in a way that changes who can call what.
package authpolicy

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"

	v1 "github.com/reh3376/career-site/services/api/gen/career/v1"
	"github.com/reh3376/career-site/services/api/internal/servicetoken"
)

// protoPackage is the only package this validates. The registry also
// holds descriptors for everything linked into the binary, including
// google.protobuf and grpc health, and those carry no `career.v1.auth`
// option and are not ours to police.
const protoPackage = "career.v1"

// Map holds one level per RPC, keyed the way Connect names a procedure
// at request time: "/career.v1.AdminService/GetMembers", which is
// exactly connect.Spec.Procedure. Keying it that way means the
// interceptor in S3 does a single map lookup with no string surgery on
// the hot path, and no opportunity to derive the key differently from
// how it was derived here.
type Map map[string]Policy

// Policy is everything the interceptor needs about one procedure.
type Policy struct {
	Level v1.AuthLevel
	// AllowUnverified drops the active-account requirement, leaving the
	// session requirement in place. Only meaningful with MEMBER, which
	// BuildFrom enforces.
	AllowUnverified bool
	// ServiceScope is the service-token scope the method needs. Set on
	// every SERVICE method and on no other, which BuildFrom enforces,
	// and always one of the vocabulary in internal/servicetoken.
	ServiceScope string
	// ServiceScopeOr is the other scopes that open the method: a token
	// holding ServiceScope or any of these may call it. Empty on most.
	ServiceScopeOr []string
}

// Opens reports whether a token holding these scopes may call the
// method.
func (p Policy) Opens(held []string) bool {
	// A method with no scope is one no token calls. Without this an
	// empty scope among a token's would match it.
	if p.ServiceScope == "" {
		return false
	}
	if slices.Contains(held, p.ServiceScope) {
		return true
	}
	return slices.ContainsFunc(p.ServiceScopeOr, func(s string) bool { return slices.Contains(held, s) })
}

// Lookup returns the policy for a procedure.
//
// A procedure that is not in the map returns false, and the caller must
// treat that as **deny**, per D2 of the sprint plan. Build() makes an
// unknown procedure impossible for anything in career.v1, so a miss
// means either a service outside our proto package or a map that was
// not built by Build() — neither of which should be allowed through on
// the strength of a lookup that failed.
func (m Map) Lookup(procedure string) (Policy, bool) {
	p, ok := m[procedure]
	return p, ok
}

// Level is Lookup when only the level matters.
func (m Map) Level(procedure string) (v1.AuthLevel, bool) {
	p, ok := m[procedure]
	return p.Level, ok
}

// Build walks the registered file descriptors and reads the declared
// level for every method in career.v1.
//
// It returns an error naming every method that declares no level. That
// error is fatal at startup by design: the enum's own comment in
// options.proto claims "Lint fails any method that leaves the level
// unspecified", and no such lint rule ever existed. That all 158 methods
// happen to declare one today is care, not a control. This is the
// control.
//
// Every declared method is included, including the methods of services
// that server.go does not currently mount (HomeService, ContentService,
// DownloadService as of 2026-10-09). Their routes do not exist, so they
// are unreachable rather than unprotected, but validating them anyway
// means mounting one later cannot introduce an unannotated method.
func Build() (Map, error) {
	return BuildFrom(protoregistry.GlobalFiles)
}

// BuildFrom is Build against a specific registry.
//
// It exists so the "refuse to start on an unannotated method" path can
// be tested, which needs a registry containing such a method. Every
// method in the real binary declares a level, so against GlobalFiles
// that path is unreachable and would otherwise be asserted by reading
// it rather than by running it.
func BuildFrom(files *protoregistry.Files) (Map, error) {
	out := Map{}
	var missing, misplaced, badScope []string

	files.RangeFiles(func(fd protoreflect.FileDescriptor) bool {
		if fd.Package() != protoPackage {
			return true
		}
		svcs := fd.Services()
		for i := range svcs.Len() {
			svc := svcs.Get(i)
			methods := svc.Methods()
			for j := range methods.Len() {
				m := methods.Get(j)
				procedure := fmt.Sprintf("/%s/%s", svc.FullName(), m.Name())

				lvl := declaredLevel(m)
				if lvl == v1.AuthLevel_AUTH_LEVEL_UNSPECIFIED {
					missing = append(missing, procedure)
					continue
				}

				// `allow_unverified` only means something alongside
				// MEMBER. PUBLIC resolves no session at all, so there is
				// no account whose status could be waived, and ADMIN
				// waiving the active check would let a disabled admin
				// keep every admin method. Either is a contract mistake
				// rather than a configuration choice, so it is a boot
				// failure like a missing level: see D2.
				unverified := declaredAllowUnverified(m)
				if unverified && lvl != v1.AuthLevel_AUTH_LEVEL_MEMBER {
					misplaced = append(misplaced, fmt.Sprintf(
						"%s (declares %s)", procedure,
						strings.TrimPrefix(lvl.String(), "AUTH_LEVEL_")))
					continue
				}

				// A SERVICE method is reached with a scoped token, so it
				// has to say which scope, and the scope has to be one a
				// token can hold. A scope on any other level would read
				// as a restriction and restrict nothing: a session is
				// not checked against scopes. All three are contract
				// mistakes, and a boot failure like the ones above.
				scope := declaredServiceScope(m)
				switch {
				case lvl == v1.AuthLevel_AUTH_LEVEL_SERVICE && scope == "":
					badScope = append(badScope, procedure+" (SERVICE with no service_scope)")
					continue
				case lvl == v1.AuthLevel_AUTH_LEVEL_SERVICE && !servicetoken.ValidScope(scope):
					badScope = append(badScope, fmt.Sprintf(
						"%s (service_scope %q is not in the vocabulary)", procedure, scope))
					continue
				case lvl != v1.AuthLevel_AUTH_LEVEL_SERVICE && scope != "":
					badScope = append(badScope, fmt.Sprintf(
						"%s (service_scope on a %s method)", procedure,
						strings.TrimPrefix(lvl.String(), "AUTH_LEVEL_")))
					continue
				}

				also := declaredServiceScopeOr(m)
				if bad := wrongScopeOr(scope, also); bad != "" {
					badScope = append(badScope, procedure+" ("+bad+")")
					continue
				}

				out[procedure] = Policy{Level: lvl, AllowUnverified: unverified, ServiceScope: scope, ServiceScopeOr: also}
			}
		}
		return true
	})

	// An empty map is not a clean result. If the descriptors are not
	// registered, or protoPackage no longer matches what the generated
	// code declares, the walk above finds nothing and reports no
	// missing levels, which looks identical to success. Enforcing on an
	// empty map would then deny every request, and the reason would be
	// a silent no-op here rather than anything visible.
	// Checked after the two specific failures below would have been
	// collected, but reported before them, so ordering matters: a
	// method rejected for a misplaced option is not added to `out`, so
	// a registry holding only such methods leaves the map empty. This
	// guard firing first would report "the descriptors are not linked
	// in" for what is really a one-line contract mistake, which is a
	// worse diagnosis than no diagnosis.
	if len(out) == 0 && len(missing) == 0 && len(misplaced) == 0 && len(badScope) == 0 {
		return nil, fmt.Errorf(
			"no %s methods found in the proto registry: the descriptors are "+
				"not linked in, or the package name has changed", protoPackage)
	}

	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, fmt.Errorf(
			"%d method(s) declare no career.v1.auth level, so there is no "+
				"policy to enforce for them:\n  %s",
			len(missing), strings.Join(missing, "\n  "))
	}

	if len(misplaced) > 0 {
		sort.Strings(misplaced)
		return nil, fmt.Errorf(
			"%d method(s) declare career.v1.allow_unverified without "+
				"AUTH_LEVEL_MEMBER, where it has no meaning:\n  %s",
			len(misplaced), strings.Join(misplaced, "\n  "))
	}

	if len(badScope) > 0 {
		sort.Strings(badScope)
		return nil, fmt.Errorf(
			"%d method(s) declare career.v1.service_scope wrongly: a SERVICE "+
				"method needs one from the vocabulary (%s), and no other "+
				"method may carry one:\n  %s",
			len(badScope), strings.Join(servicetoken.Scopes, ", "),
			strings.Join(badScope, "\n  "))
	}

	return out, nil
}

// declaredServiceScope reads the service_scope option.
func declaredServiceScope(m protoreflect.MethodDescriptor) string {
	opts := m.Options()
	if opts == nil {
		return ""
	}
	v, _ := proto.GetExtension(opts, v1.E_ServiceScope).(string)
	return v
}

// declaredServiceScopeOr reads the service_scope_or option.
func declaredServiceScopeOr(m protoreflect.MethodDescriptor) []string {
	opts := m.Options()
	if opts == nil {
		return nil
	}
	v, _ := proto.GetExtension(opts, v1.E_ServiceScopeOr).([]string)
	return v
}

// wrongScopeOr says what is wrong with a method's service_scope_or, or
// nothing. By the time it is asked, scope is in the vocabulary on a
// SERVICE method and empty on every other.
func wrongScopeOr(scope string, also []string) string {
	if len(also) > 0 && scope == "" {
		return "service_scope_or without service_scope"
	}
	for i, s := range also {
		switch {
		case !servicetoken.ValidScope(s):
			return fmt.Sprintf("service_scope_or %q is not in the vocabulary", s)
		case s == scope:
			return fmt.Sprintf("service_scope_or repeats service_scope %q", s)
		case slices.Contains(also[:i], s):
			return fmt.Sprintf("service_scope_or names %q twice", s)
		}
	}
	return ""
}

// declaredAllowUnverified reads the allow_unverified option.
func declaredAllowUnverified(m protoreflect.MethodDescriptor) bool {
	opts := m.Options()
	if opts == nil {
		return false
	}
	v, ok := proto.GetExtension(opts, v1.E_AllowUnverified).(bool)
	return ok && v
}

// declaredLevel reads the option off one method descriptor.
func declaredLevel(m protoreflect.MethodDescriptor) v1.AuthLevel {
	opts := m.Options()
	if opts == nil {
		return v1.AuthLevel_AUTH_LEVEL_UNSPECIFIED
	}
	// An unset extension reads as the zero value, which is
	// AUTH_LEVEL_UNSPECIFIED, so a missing option and an explicitly
	// unspecified one are the same thing here. They should be: both
	// mean nothing said what this method requires.
	lvl, ok := proto.GetExtension(opts, v1.E_Auth).(v1.AuthLevel)
	if !ok {
		return v1.AuthLevel_AUTH_LEVEL_UNSPECIFIED
	}
	return lvl
}

// Distribution counts methods per level, for the one line the server
// logs at boot. The counts are worth having in the log rather than only
// in a document: they are how somebody notices that a change moved
// eleven methods from MEMBER to PUBLIC without reading the diff.
func (m Map) Distribution() map[v1.AuthLevel]int {
	out := map[v1.AuthLevel]int{}
	for _, p := range m {
		out[p.Level]++
	}
	return out
}

// Summary renders the distribution as one short line: the session
// levels strongest first, then SERVICE, which is not on that ladder.
func (m Map) Summary() string {
	d := m.Distribution()
	parts := make([]string, 0, 4)
	for _, lvl := range []v1.AuthLevel{
		v1.AuthLevel_AUTH_LEVEL_ADMIN,
		v1.AuthLevel_AUTH_LEVEL_MEMBER,
		v1.AuthLevel_AUTH_LEVEL_PUBLIC,
		v1.AuthLevel_AUTH_LEVEL_SERVICE,
	} {
		parts = append(parts, fmt.Sprintf("%s=%d",
			strings.ToLower(strings.TrimPrefix(lvl.String(), "AUTH_LEVEL_")),
			d[lvl]))
	}
	return fmt.Sprintf("%d methods: %s", len(m), strings.Join(parts, " "))
}
