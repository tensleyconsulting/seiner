package app

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/tensleyconsulting/seiner/internal/model"
	"github.com/tensleyconsulting/seiner/internal/ui/actions"
)

const maxJumpHistory = 50

type jumpEntry struct {
	rowKey string
	name   string
}

type pendingJump struct {
	ref      model.Ref
	scopeID  string
	parentID string
	facetID  string
}

func (m Model) openFollow() (Model, tea.Cmd) {
	r, ok := m.selectedResource()
	if !ok {
		m.status.SetFlash("select a resource")
		return m, nil
	}
	refs := m.refsFor(r)
	if len(refs) == 0 {
		m.status.SetFlash("no references to follow")
		return m, nil
	}
	m.followMenu = actions.NewFollow(refs, m.keys)
	m.showFollow = true
	return m, nil
}

// refsFor returns outbound references from r followed by inbound ("Used by")
// references from any loaded resource across scopes and facets.
func (m Model) refsFor(r model.Resource) []model.Ref {
	out := model.Refs(r)
	in := model.UsedBy(r, m.allLoadedResources())
	if len(in) == 0 {
		return out
	}
	return append(out, in...)
}

func (m Model) allLoadedResources() []model.Resource {
	var pool []model.Resource
	seen := map[string]bool{}
	for _, bySvc := range m.outline.cache {
		for _, list := range bySvc {
			for _, r := range list {
				if r.ID == "" || seen[r.ID] {
					continue
				}
				seen[r.ID] = true
				pool = append(pool, r)
			}
		}
	}
	return pool
}

func (m Model) confirmFollow() (Model, tea.Cmd) {
	m.showFollow = false
	ref, ok := m.followMenu.Selected()
	if !ok {
		return m, nil
	}
	return m.followRef(ref)
}

func (m *Model) pushJump() {
	row, ok := m.nav.SelectedRow()
	if !ok {
		return
	}
	entry := jumpEntry{rowKey: row.Key(), name: row.Resource.Name}
	if n := len(m.jumpStack); n > 0 && m.jumpStack[n-1].rowKey == entry.rowKey {
		return
	}
	m.jumpStack = append(m.jumpStack, entry)
	if len(m.jumpStack) > maxJumpHistory {
		m.jumpStack = m.jumpStack[len(m.jumpStack)-maxJumpHistory:]
	}
}

func (m *Model) popJump() (jumpEntry, bool) {
	if len(m.jumpStack) == 0 {
		return jumpEntry{}, false
	}
	last := m.jumpStack[len(m.jumpStack)-1]
	m.jumpStack = m.jumpStack[:len(m.jumpStack)-1]
	return last, true
}

func (m Model) jumpBack() (Model, tea.Cmd) {
	entry, ok := m.popJump()
	if !ok {
		m.status.SetFlash("no jump history")
		return m, nil
	}
	m.pendingJump = nil
	if m.search.Query != "" {
		m.search.Deactivate(true)
		m.outline.clearSearchOverrides()
	}
	m.rebuildOutline()
	m.nav.SelectKey(entry.rowKey)
	m.syncDetails()
	m.focus = PaneNav
	m.syncLayout()
	m.status.SetFlash("back to " + entry.name)
	return m, nil
}

func (m Model) followRef(ref model.Ref) (Model, tea.Cmd) {
	m.pushJump()
	if m.search.Query != "" {
		m.search.Deactivate(true)
		m.outline.clearSearchOverrides()
	}

	// Bare CRM scope jump (organization, folder, or project).
	if k := model.ScopeKind(ref.Target); k != "" && ref.Target == ref.ScopeID {
		targetID := m.resolveScopeID(ref.Target)
		if m.tree.ID != "" {
			if _, ok := m.tree.Find(targetID); !ok {
				m.popJump()
				m.status.SetFlash("scope not in tree: " + ref.Name)
				return m, nil
			}
		}
		m.revealPath(targetID)
		m.ensureCloudPlatformOpen(targetID)
		m.rebuildOutline()
		m.nav.SelectKey(targetID)
		m.syncDetails()
		m.focus = PaneNav
		m.syncLayout()
		m.status.SetFlash("jumped to " + m.scopeName(targetID) + " (b to go back)")
		return m, nil
	}

	scopeID := m.resolveScopeID(ref.ScopeID)
	if scopeID == "" {
		scopeID = m.scope.ID
	}
	if m.tree.ID != "" {
		if _, ok := m.tree.Find(scopeID); !ok {
			m.popJump()
			m.status.SetFlash("scope not in tree: " + scopeID)
			return m, nil
		}
	}

	key := scopeKey(scopeID)
	if !m.outline.complete[key] {
		m.pendingJump = &pendingJump{ref: ref, scopeID: scopeID}
		m.revealPath(scopeID)
		m.ensureCloudPlatformOpen(scopeID)
		m.rebuildOutline()
		m.status.SetFlash("loading " + m.scopeName(scopeID) + "…")
		cmd := m.startScope(scopeID, false)
		return m, cmd
	}

	return m.completeJump(ref, scopeID)
}

func (m Model) completeJump(ref model.Ref, scopeID string) (Model, tea.Cmd) {
	items := model.Roots(m.outline.items(scopeKey(scopeID)))

	// 1. Direct top-level match (exact ID, or service+name fallback for short refs).
	if target, ok := matchResource(items, ref); ok {
		m.pendingJump = nil
		m.revealPath(scopeID)
		m.ensureCloudPlatformOpen(scopeID)
		m.openServicePath(scopeID, target.Service, target.Name)
		m.rebuildOutline()
		m.nav.SelectKey(target.ID)
		m.syncDetails()
		m.focus = PaneNav
		m.syncLayout()
		m.status.SetFlash("jumped to " + target.Name + " (b to go back)")
		return m, nil
	}

	// 2. Nested child match: find the longest top-level parent prefix (e.g. KMS Key Ring for a KMS Key).
	if parent, ok := matchParentPrefix(items, ref.Target); ok {
		m.revealPath(scopeID)
		m.ensureCloudPlatformOpen(scopeID)
		m.openServicePath(scopeID, parent.Service, parent.Name)

		f, hasFacet := pickTargetFacet(parent, ref.Service)
		if !hasFacet {
			m.pendingJump = nil
			m.rebuildOutline()
			m.nav.SelectKey(parent.ID)
			m.syncDetails()
			m.focus = PaneNav
			m.syncLayout()
			m.status.SetFlash("jumped to " + parent.Name + " (b to go back)")
			return m, nil
		}

		fkey := facetLoadKey(parent.ID, f.ID)
		if !f.Inline {
			m.outline.showFacets[parent.ID] = true
		}
		if m.outline.complete[fkey] {
			m.outline.showKids[fkey] = true
			return m.finishFacetJump(ref, parent, f), nil
		}

		m.pendingJump = &pendingJump{ref: ref, scopeID: scopeID, parentID: parent.ID, facetID: f.ID}
		m.status.SetFlash("loading " + strings.ToLower(f.Label) + "…")
		cmd := m.startRelated(parent, f, false)
		m.rebuildOutline()
		m.nav.SelectKey(parent.ID)
		m.syncDetails()
		m.focus = PaneNav
		m.syncLayout()
		return m, cmd
	}

	m.pendingJump = nil
	m.popJump()
	m.status.SetFlash("target not found: " + ref.Name)
	return m, nil
}

func (m Model) finishFacetJump(ref model.Ref, parent model.Resource, f model.Facet) Model {
	m.pendingJump = nil
	fkey := facetLoadKey(parent.ID, f.ID)
	m.outline.showKids[fkey] = true
	kids := m.outline.items(fkey)
	targetID := parent.ID
	targetName := parent.Name
	if child, ok := matchResource(kids, ref); ok {
		targetID = child.ID
		targetName = child.Name
	} else if child, ok := matchParentPrefix(kids, ref.Target); ok {
		targetID = child.ID
		targetName = child.Name
	}
	m.rebuildOutline()
	m.nav.SelectKey(targetID)
	m.syncDetails()
	m.focus = PaneNav
	m.syncLayout()
	m.status.SetFlash("jumped to " + targetName + " (b to go back)")
	return m
}

// resolveScopeID turns a project number scope ("projects/123456789012") into
// its project ID scope ("projects/demo-project") when present in m.tree.
func (m Model) resolveScopeID(scopeID string) string {
	if scopeID == "" || m.tree.ID == "" {
		return scopeID
	}
	if _, ok := m.tree.Find(scopeID); ok {
		return scopeID
	}
	num, ok := model.ProjectID(scopeID)
	if !ok {
		return scopeID
	}
	if id, found := findProjectByNumber(m.tree, num); found {
		return id
	}
	return scopeID
}

func findProjectByNumber(n model.HierarchyNode, number string) (string, bool) {
	if n.Kind == model.KindProject && n.Number == number {
		return n.ID, true
	}
	for _, ch := range n.Children {
		if id, ok := findProjectByNumber(ch, number); ok {
			return id, true
		}
	}
	return "", false
}

// ensureCloudPlatformOpen ensures the Cloud Platform product node above
// scopeID (under its owning organization or the synthetic root) is open.
func (m *Model) ensureCloudPlatformOpen(scopeID string) {
	for _, n := range m.pathToID(scopeID) {
		if n.Kind == model.KindOrg || n.Kind == model.KindRoot {
			platID := model.ProductGroupID(n.ID, model.ServiceCloudPlatform)
			m.outline.showKids[loadKey{parent: platID}] = true
		}
	}
}

// openServicePath expands the product group(s) and collection row for svc
// under scopeID, and enables Google service accounts if jumping to one.
func (m *Model) openServicePath(scopeID string, svc model.ServiceType, name string) {
	spec, ok := model.Spec(svc)
	if !ok {
		return
	}
	ownerID := scopeID
	if spec.Group != "" {
		if gSpec, ok := model.Spec(spec.Group); ok && gSpec.Group != "" && gSpec.Group != spec.Group {
			outerID := model.ProductGroupID(ownerID, gSpec.Group)
			m.outline.showKids[loadKey{parent: outerID}] = true
			ownerID = outerID
		}
		prodID := model.ProductGroupID(ownerID, spec.Group)
		m.outline.showKids[loadKey{parent: prodID}] = true
		ownerID = prodID
	}
	collID := model.CollectionID(ownerID, svc)
	m.outline.showKids[loadKey{parent: collID}] = true
	if svc == model.ServiceServiceAccount && model.GoogleServiceAccount(name) {
		m.outline.googleSAs[collID] = true
	}
}

func matchResource(items []model.Resource, ref model.Ref) (model.Resource, bool) {
	for _, r := range items {
		if r.ID == ref.Target {
			return r, true
		}
	}
	if ref.Service != "" && ref.Name != "" {
		for _, r := range items {
			if r.Service == ref.Service && strings.EqualFold(r.Name, ref.Name) {
				return r, true
			}
		}
	}
	return model.Resource{}, false
}

func matchParentPrefix(items []model.Resource, target string) (model.Resource, bool) {
	var best model.Resource
	found := false
	for _, r := range items {
		if r.ID != "" && strings.HasPrefix(target, r.ID+"/") {
			if !found || len(r.ID) > len(best.ID) {
				best = r
				found = true
			}
		}
	}
	return best, found
}

func pickTargetFacet(parent model.Resource, targetSvc model.ServiceType) (model.Facet, bool) {
	if f, ok := parent.InlineFacet(); ok {
		return f, true
	}
	wantFacet := ""
	switch targetSvc {
	case model.ServiceKMSKey, model.ServiceKMSKeyVersion:
		wantFacet = model.FacetKeys
	case model.ServiceSubnet:
		wantFacet = model.FacetSubnets
	case model.ServiceBigQueryTable:
		wantFacet = model.FacetTables
	case model.ServiceCloudRunRevision:
		wantFacet = model.FacetRevisions
	case model.ServicePerimeter:
		wantFacet = model.FacetPerimeters
	case model.ServiceAccessLevel:
		wantFacet = model.FacetAccessLevels
	}
	if wantFacet != "" {
		for _, f := range parent.Facets {
			if f.ID == wantFacet {
				return f, true
			}
		}
	}
	for _, f := range parent.Facets {
		if f.ID != model.FacetPermissions {
			return f, true
		}
	}
	return model.Facet{}, false
}
