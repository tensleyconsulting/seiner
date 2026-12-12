package model

import (
	"slices"
	"strings"
)

// Ref is a jumpable GCP resource reference extracted from a Resource's
// fields or lists.
type Ref struct {
	// Field is the source field or list label ("kmsKey", "network", "serviceAccount").
	Field string
	// Target is the canonical relative resource name to jump to.
	Target string
	// ScopeID is the CRM scope owning Target ("projects/p", "folders/f", "organizations/o").
	ScopeID string
	// Service is an optional hint for the target resource's service type.
	Service ServiceType
	// Name is the short display name of Target.
	Name string
	// Inbound is true for reverse ("Used by") references where Target
	// references the selected resource.
	Inbound bool
}

// Refs extracts deduplicated, ordered resource references from r's fields
// and lists. It never emits a self-reference to r.ID.
func Refs(r Resource) []Ref {
	var out []Ref
	seen := map[string]bool{}
	add := func(ref Ref) {
		if ref.Target == "" || ref.Target == r.ID || seen[ref.Target] {
			return
		}
		if ref.ScopeID == "" {
			if p, ok := ParseName(ref.Target); ok {
				ref.ScopeID = p.Scope
			} else {
				ref.ScopeID = r.ScopeID
			}
		}
		if ref.Name == "" {
			ref.Name = refDisplayName(ref.Target)
		}
		seen[ref.Target] = true
		out = append(out, ref)
	}

	for _, f := range r.Fields {
		for _, ref := range refsFromField(r, f.Key, f.Value) {
			add(ref)
		}
	}
	for _, l := range r.Lists {
		for _, item := range l.Items {
			for _, ref := range refsFromListItem(r, l.ID, l.Label, item) {
				add(ref)
			}
		}
	}
	return out
}

// UsedBy returns inbound references from resources in pool that point to
// target. Results are deduplicated by referencing resource ID and sorted by
// name.
func UsedBy(target Resource, pool []Resource) []Ref {
	if target.ID == "" || target.IsSynthetic() {
		return nil
	}
	var out []Ref
	seen := map[string]bool{}
	for _, r := range pool {
		if r.ID == "" || r.ID == target.ID || r.IsSynthetic() || seen[r.ID] {
			continue
		}
		for _, ref := range Refs(r) {
			if refMatchesTarget(ref, target) {
				seen[r.ID] = true
				out = append(out, Ref{
					Field:   ref.Field,
					Target:  r.ID,
					ScopeID: r.ScopeID,
					Service: r.Service,
					Name:    r.Name,
					Inbound: true,
				})
				break
			}
		}
	}
	slices.SortStableFunc(out, func(a, b Ref) int {
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return strings.Compare(a.Target, b.Target)
	})
	return out
}

func refMatchesTarget(ref Ref, target Resource) bool {
	if ref.Target == target.ID {
		return true
	}
	// A reference to a child resource (e.g. a KMS key inside a key ring)
	// also counts as using its non-scope parent resource.
	if !target.IsScope() && strings.HasPrefix(ref.Target, target.ID+"/") {
		return true
	}
	if ref.Service != "" && ref.Service == target.Service && ref.Name != "" && strings.EqualFold(ref.Name, target.Name) {
		if ref.ScopeID == "" || target.ScopeID == "" || ref.ScopeID == target.ScopeID {
			return true
		}
	}
	return false
}

func refsFromField(r Resource, key, val string) []Ref {
	val = strings.TrimSpace(val)
	if val == "" {
		return nil
	}

	// Well-known host-prefixed destinations (e.g. Log Sink destinations).
	if ref, ok := parseDestinationRef(r.ScopeID, key, val); ok {
		return []Ref{ref}
	}

	// Direct relative resource name (projects/..., folders/..., organizations/...).
	if ref, ok := parsePathRef(key, val); ok {
		return []Ref{ref}
	}

	// Comma-separated values may contain multiple short or full references.
	parts := splitRefList(val)

	switch key {
	case "serviceAccount":
		return serviceAccountRefs(r.ScopeID, key, parts)
	case "network":
		return shortProjectRefs(r.ScopeID, key, parts, "global/networks", ServiceVPC)
	case "template":
		return shortProjectRefs(r.ScopeID, key, parts, "global/instanceTemplates", ServiceInstanceTemplate)
	case "cloudArmor":
		return shortProjectRefs(r.ScopeID, key, parts, "global/securityPolicies", ServiceCloudArmor)
	case "healthChecks":
		return shortProjectRefs(r.ScopeID, key, parts, "global/healthChecks", ServiceHealthCheck)
	case "topic":
		return shortProjectRefs(r.ScopeID, key, parts, "topics", ServicePubSub)
	case "schema":
		return shortProjectRefs(r.ScopeID, key, parts, "schemas", ServicePubSubSchema)
	case "backendService":
		return shortNameRefs(r.ScopeID, key, parts, ServiceBackendService)
	case "vm":
		return shortNameRefs(r.ScopeID, key, parts, ServiceComputeEngine)
	}

	// Scan tokens for embedded relative resource names (e.g. "foo projects/p/...").
	var out []Ref
	for _, tok := range strings.Fields(val) {
		tok = strings.Trim(tok, ",;()[]\"'")
		if ref, ok := parsePathRef(key, tok); ok {
			out = append(out, ref)
		}
	}
	return out
}

func refsFromListItem(r Resource, listID, label, item string) []Ref {
	item = strings.TrimSpace(item)
	if item == "" {
		return nil
	}
	if strings.HasPrefix(item, "serviceAccount:") {
		email := strings.TrimPrefix(item, "serviceAccount:")
		return serviceAccountRefs(r.ScopeID, label, []string{email})
	}
	if ref, ok := parseDestinationRef(r.ScopeID, label, item); ok {
		return []Ref{ref}
	}
	if ref, ok := parsePathRef(label, item); ok {
		return []Ref{ref}
	}
	if listID == ListInstanceGroups {
		if ref, ok := parsePathRef(label, item); ok {
			return []Ref{ref}
		}
	}
	return nil
}

func parseDestinationRef(scopeID, field, val string) (Ref, bool) {
	if bucket, ok := strings.CutPrefix(val, "storage.googleapis.com/"); ok && bucket != "" {
		bucket = strings.TrimSuffix(bucket, "/")
		if p, ok := ProjectID(scopeID); ok {
			return Ref{
				Field:   field,
				Target:  "projects/" + p + "/buckets/" + bucket,
				ScopeID: scopeID,
				Service: ServiceCloudStorage,
				Name:    bucket,
			}, true
		}
		return Ref{
			Field:   field,
			Target:  "buckets/" + bucket,
			ScopeID: scopeID,
			Service: ServiceCloudStorage,
			Name:    bucket,
		}, true
	}
	for _, host := range []string{"bigquery.googleapis.com/", "pubsub.googleapis.com/", "logging.googleapis.com/"} {
		if rest, ok := strings.CutPrefix(val, host); ok {
			return parsePathRef(field, rest)
		}
	}
	return Ref{}, false
}

func parsePathRef(field, val string) (Ref, bool) {
	p, ok := ParseName(val)
	if !ok {
		return Ref{}, false
	}
	// Strip /cryptoKeyVersions/N to target the key or version cleanly; keep
	// the full target so exact matches win and prefix matching falls back
	// to the parent key or key ring.
	svc := serviceForKind(p)
	name := p.Name
	if len(p.Rest) >= 2 {
		name = p.Rest[len(p.Rest)-1]
	}
	return Ref{
		Field:   field,
		Target:  strings.TrimSpace(val),
		ScopeID: p.Scope,
		Service: svc,
		Name:    name,
	}, true
}

func serviceForKind(p ParsedName) ServiceType {
	if len(p.Rest) >= 2 {
		switch p.Rest[len(p.Rest)-2] {
		case "cryptoKeys":
			return ServiceKMSKey
		case "cryptoKeyVersions":
			return ServiceKMSKeyVersion
		case "tables":
			return ServiceBigQueryTable
		case "servicePerimeters":
			return ServicePerimeter
		case "accessLevels":
			return ServiceAccessLevel
		}
	}
	switch p.Kind {
	case "organizations":
		return ServiceOrganization
	case "folders":
		return ServiceFolder
	case "projects":
		return ServiceProject
	case "buckets":
		return ServiceCloudStorage
	case "clusters":
		return ServiceGKE
	case "instances":
		return ServiceComputeEngine
	case "networks":
		return ServiceVPC
	case "subnetworks":
		return ServiceSubnet
	case "firewalls":
		return ServiceFirewall
	case "disks":
		return ServiceDisk
	case "instanceTemplates":
		return ServiceInstanceTemplate
	case "instanceGroupManagers":
		return ServiceInstanceGroup
	case "healthChecks":
		return ServiceHealthCheck
	case "securityPolicies":
		return ServiceCloudArmor
	case "backendServices":
		return ServiceBackendService
	case "forwardingRules":
		return ServiceForwardingRule
	case "datasets":
		return ServiceBigQueryDataset
	case "topics":
		return ServicePubSub
	case "subscriptions":
		return ServicePubSubSubscription
	case "schemas":
		return ServicePubSubSchema
	case "services":
		return ServiceCloudRun
	case "jobs":
		return ServiceCloudRunJob
	case "functions":
		return ServiceCloudFunctions
	case "secrets":
		return ServiceSecretManager
	case "keyRings":
		return ServiceKMS
	case "serviceAccounts":
		return ServiceServiceAccount
	case "sinks":
		return ServiceLogSink
	case "databases":
		return ServiceFirestore
	}
	return ""
}

func serviceAccountRefs(scopeID, field string, parts []string) []Ref {
	var out []Ref
	for _, raw := range parts {
		email := strings.TrimPrefix(strings.TrimSpace(raw), "serviceAccount:")
		if !strings.Contains(email, "@") || strings.ContainsAny(email, " \t") {
			continue
		}
		targetScope := scopeID
		if _, domain, ok := strings.Cut(email, "@"); ok {
			if proj, ok := strings.CutSuffix(domain, ".iam.gserviceaccount.com"); ok && proj != "" {
				targetScope = ProjectScope(proj)
			}
		}
		proj, ok := ProjectID(targetScope)
		if !ok {
			continue
		}
		out = append(out, Ref{
			Field:   field,
			Target:  "projects/" + proj + "/serviceAccounts/" + email,
			ScopeID: targetScope,
			Service: ServiceServiceAccount,
			Name:    email,
		})
	}
	return out
}

func shortProjectRefs(scopeID, field string, parts []string, collection string, svc ServiceType) []Ref {
	proj, ok := ProjectID(scopeID)
	if !ok {
		return nil
	}
	var out []Ref
	for _, name := range parts {
		if ref, ok := parsePathRef(field, name); ok {
			out = append(out, ref)
			continue
		}
		if name == "" || strings.ContainsAny(name, " \t/") {
			continue
		}
		out = append(out, Ref{
			Field:   field,
			Target:  "projects/" + proj + "/" + collection + "/" + name,
			ScopeID: scopeID,
			Service: svc,
			Name:    name,
		})
	}
	return out
}

func shortNameRefs(scopeID, field string, parts []string, svc ServiceType) []Ref {
	var out []Ref
	for _, name := range parts {
		if ref, ok := parsePathRef(field, name); ok {
			out = append(out, ref)
			continue
		}
		if name == "" || strings.ContainsAny(name, " \t/") {
			continue
		}
		out = append(out, Ref{
			Field:   field,
			Target:  scopeID + "/" + string(svc) + "/" + name,
			ScopeID: scopeID,
			Service: svc,
			Name:    name,
		})
	}
	return out
}

func splitRefList(val string) []string {
	raw := strings.Split(val, ",")
	out := make([]string, 0, len(raw))
	for _, s := range raw {
		s = strings.TrimSpace(s)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func refDisplayName(target string) string {
	if i := strings.LastIndexByte(target, '/'); i >= 0 && i+1 < len(target) {
		return target[i+1:]
	}
	return target
}
