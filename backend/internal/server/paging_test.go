package server

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey/backend/internal/api"
	"github.com/hearthkey/hearthkey/backend/internal/httpx"
)

// pageOf follows a list route to its end, limit rows at a time, and returns
// the rows and how many pages it took, as walk checks them.
func pageOf[T any](s *dbServer, path, token string, limit int, rows func(T) []string) ([]string, int) {
	s.t.Helper()
	return walk(s, http.MethodGet, path, token, nil, limit, rows)
}

// A walkedPage is one page walk fetched: its rows and its paging fields.
type walkedPage struct {
	rows []string
	info httpx.PageInfo
}

// fetchPage asks for one page of a list route.
func fetchPage[T any](s *dbServer, method, path, token string, body any, limit int, cursor string, rows func(T) []string) walkedPage {
	s.t.Helper()
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	q := path + sep + "limit=" + strconv.Itoa(limit)
	if cursor != "" {
		q += "&cursor=" + url.QueryEscape(cursor)
	}
	var page T
	res := s.call(method, q, token, body, &page)
	if res.StatusCode != http.StatusOK {
		s.t.Fatalf("%s %s: %d", method, q, res.StatusCode)
	}
	return walkedPage{rows: rows(page), info: pageInfo(page)}
}

// walk follows a list route to its end, limit rows at a time, and then back
// to its start through prevCursor. Going forward every page must answer the
// same total and an offset that counts the rows of the pages before it, the
// first page no prevCursor and the second the start cursor; going back, the
// page each prevCursor answers must be the one served going forward, rows,
// cursors, total and offset alike.
func walk[T any](s *dbServer, method, path, token string, body any, limit int, rows func(T) []string) ([]string, int) {
	s.t.Helper()
	var all []string
	var pages []walkedPage
	cursor := ""
	for {
		page := fetchPage(s, method, path, token, body, limit, cursor, rows)
		if len(pages) > 0 && page.info.TotalCount != pages[0].info.TotalCount {
			s.t.Fatalf("%s: totalCount %d, earlier pages said %d", path, page.info.TotalCount, pages[0].info.TotalCount)
		}
		if page.info.Offset != len(all) {
			s.t.Fatalf("%s page %d: offset %d after %d rows", path, len(pages)+1, page.info.Offset, len(all))
		}
		switch {
		case len(pages) == 0 && page.info.PrevCursor != nil:
			s.t.Fatalf("%s: the first page has a prevCursor %q", path, *page.info.PrevCursor)
		case len(pages) == 1 && (page.info.PrevCursor == nil || *page.info.PrevCursor != httpx.StartCursor):
			s.t.Fatalf("%s: the second page's prevCursor is %v, not the start", path, page.info.PrevCursor)
		case len(pages) > 1 && page.info.PrevCursor == nil:
			s.t.Fatalf("%s page %d: no prevCursor", path, len(pages)+1)
		}
		pages = append(pages, page)
		all = append(all, page.rows...)
		if page.info.NextCursor == nil {
			break
		}
		cursor = *page.info.NextCursor
		if len(pages) > 50 {
			s.t.Fatalf("%s: no end in sight", path)
		}
	}
	if total := pages[0].info.TotalCount; total != len(all) {
		s.t.Fatalf("%s: totalCount %d, but the pages held %d rows: %v", path, total, len(all), all)
	}
	for i := len(pages) - 1; i > 0; i-- {
		back := fetchPage(s, method, path, token, body, limit, *pages[i].info.PrevCursor, rows)
		if want := pages[i-1]; joined(back.rows) != joined(want.rows) || !samePageInfo(back.info, want.info) {
			s.t.Fatalf("%s: back from page %d answered %v %s, forward was %v %s",
				path, i+1, back.rows, showInfo(back.info), want.rows, showInfo(want.info))
		}
	}
	return all, len(pages)
}

func samePageInfo(a, b httpx.PageInfo) bool {
	same := func(x, y *string) bool { return (x == nil) == (y == nil) && (x == nil || *x == *y) }
	return same(a.NextCursor, b.NextCursor) && same(a.PrevCursor, b.PrevCursor) &&
		a.TotalCount == b.TotalCount && a.Offset == b.Offset
}

func showInfo(i httpx.PageInfo) string {
	show := func(x *string) string {
		if x == nil {
			return "null"
		}
		return strconv.Quote(*x)
	}
	return "{next " + show(i.NextCursor) + " prev " + show(i.PrevCursor) +
		" total " + strconv.Itoa(i.TotalCount) + " offset " + strconv.Itoa(i.Offset) + "}"
}

// pageInfo reads the shared fields of any list response.
func pageInfo(page any) httpx.PageInfo {
	switch p := page.(type) {
	case api.ProjectListResponse:
		return p.PageInfo
	case api.IdentityListResponse:
		return p.PageInfo
	case api.GroupListResponse:
		return p.PageInfo
	case api.GroupMemberListResponse:
		return p.PageInfo
	case api.RoleListResponse:
		return p.PageInfo
	case api.MembershipListResponse:
		return p.PageInfo
	case api.UserListResponse:
		return p.PageInfo
	case api.FolderListResponse:
		return p.PageInfo
	case api.SecretListResponse:
		return p.PageInfo
	case api.ExportSecretsResponse:
		return p.PageInfo
	case api.PrivilegeListResponse:
		return p.PageInfo
	case api.InstancePrivilegeListResponse:
		return p.PageInfo
	case api.OverviewResponse:
		return p.PageInfo
	}
	panic("pageInfo: not a list response")
}

func projectSlugs(p api.ProjectListResponse) []string {
	out := []string{}
	for _, x := range p.Projects {
		out = append(out, x.Slug)
	}
	return out
}

func joined(list []string) string { return strings.Join(list, " ") }

// totalCount is every project the caller may see, whatever the page, and
// ?search= narrows the rows and the count together, with and without
// ?all=true.
func TestProjectListCountsAndSearches(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	for _, slug := range []string{"media-one", "alpha", "media-two", "bravo", "media-three"} {
		s.project(admin, slug)
	}
	danaID, dana := s.member(admin)
	s.addMember(admin, "media-two", danaID, "viewer")

	all, pages := pageOf(s, "/api/v1/projects", admin, 2, projectSlugs)
	if joined(all) != "alpha bravo media-one media-three media-two" || pages != 3 {
		t.Fatalf("every project: %v in %d pages", all, pages)
	}
	// A search matches the slug or the name, case-insensitively, and pages.
	media, pages := pageOf(s, "/api/v1/projects?search=MEDIA", admin, 2, projectSlugs)
	if joined(media) != "media-one media-three media-two" || pages != 2 {
		t.Fatalf("search: %v in %d pages", media, pages)
	}
	if got, _ := pageOf(s, "/api/v1/projects?all=true&search=br", admin, 1, projectSlugs); joined(got) != "bravo" {
		t.Fatalf("all=true search: %v", got)
	}
	// A member's total is what they may see, not what exists.
	if got, _ := pageOf(s, "/api/v1/projects", dana, 1, projectSlugs); joined(got) != "media-two" {
		t.Fatalf("dana's projects: %v", got)
	}
	if got, _ := pageOf(s, "/api/v1/projects?search=alpha", dana, 1, projectSlugs); len(got) != 0 {
		t.Fatalf("dana's search: %v", got)
	}
}

func identityNames(p api.IdentityListResponse) []string {
	out := []string{}
	for _, x := range p.Identities {
		out = append(out, x.Name)
	}
	return out
}

// GET /identities pages in name order, counts, searches, and refuses a bad
// limit and a bad cursor like every other list.
func TestIdentityListPages(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	for _, name := range []string{"jellyfin", "backup", "Jellyseerr", "arr-stack", "ci"} {
		if res := s.call(http.MethodPost, "/api/v1/identities", admin, map[string]any{"name": name}, nil); res.StatusCode != http.StatusCreated {
			t.Fatalf("create %s: %d", name, res.StatusCode)
		}
	}
	all, pages := pageOf(s, "/api/v1/identities", admin, 2, identityNames)
	if len(all) != 5 || pages != 3 || all[0] > all[1] {
		t.Fatalf("identities: %v in %d pages", all, pages)
	}
	jelly, pages := pageOf(s, "/api/v1/identities?search=JELLY", admin, 1, identityNames)
	if len(jelly) != 2 || pages != 2 {
		t.Fatalf("search: %v in %d pages", jelly, pages)
	}
	var bad httpx.ErrorResponse
	res := s.call(http.MethodGet, "/api/v1/identities?limit=0", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "limit_invalid")
	res = s.call(http.MethodGet, "/api/v1/identities?cursor=%21%21", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "cursor_invalid")
}

func listedGroupSlugs(p api.GroupListResponse) []string {
	out := []string{}
	for _, x := range p.Groups {
		out = append(out, x.Slug)
	}
	return out
}

func memberNames(p api.GroupMemberListResponse) []string {
	out := []string{}
	for _, m := range p.Members {
		switch {
		case m.User != nil:
			out = append(out, m.User.Name)
		case m.Identity != nil:
			out = append(out, m.Identity.Name)
		}
	}
	return out
}

// Groups and their members count and search on the server.
func TestGroupListsCountAndSearch(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	platform := s.group(admin, map[string]any{"name": "Platform"})
	s.group(admin, map[string]any{"name": "Media crew", "slug": "media"})
	s.group(admin, map[string]any{"name": "Ops"})

	if all, pages := pageOf(s, "/api/v1/groups", admin, 2, listedGroupSlugs); joined(all) != "media ops platform" || pages != 2 {
		t.Fatalf("groups: %v in %d pages", all, pages)
	}
	// The name or the slug.
	if got, _ := pageOf(s, "/api/v1/groups?search=crew", admin, 1, listedGroupSlugs); joined(got) != "media" {
		t.Fatalf("by name: %v", got)
	}
	if got, _ := pageOf(s, "/api/v1/groups?search=PLAT", admin, 1, listedGroupSlugs); joined(got) != "platform" {
		t.Fatalf("by slug: %v", got)
	}

	danaID, _ := s.member(admin)
	erikID, _ := s.invited(admin, "erik@example.com", "Erik", "Steinke")
	machineID, _ := s.identity(admin)
	s.addToGroup(admin, platform.ID, "user", danaID)
	s.addToGroup(admin, platform.ID, "user", erikID)
	s.addToGroup(admin, platform.ID, "identity", machineID)
	members := "/api/v1/groups/" + platform.ID + "/members"
	if all, pages := pageOf(s, members, admin, 2, memberNames); len(all) != 3 || pages != 2 {
		t.Fatalf("members: %v in %d pages", all, pages)
	}
	for search, want := range map[string]string{
		"okafor": "Dana Okafor",  // a last name
		"ERIK@":  "Erik Steinke", // an email
		"jelly":  "jellyfin",     // an identity's name
		"nobody": "",
	} {
		if got, _ := pageOf(s, members+"?search="+url.QueryEscape(search), admin, 1, memberNames); joined(got) != want {
			t.Errorf("search %q: %v, want %q", search, got, want)
		}
	}
}

func userEmails(p api.UserListResponse) []string {
	out := []string{}
	for _, x := range p.Users {
		out = append(out, x.Email)
	}
	return out
}

// GET /users answers totalCount under its filters.
func TestUserListCounts(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.member(admin)
	s.invited(admin, "erik@example.com", "Erik", "Steinke")
	s.invite(admin, map[string]any{"email": "pending@example.com"})
	if all, pages := pageOf(s, "/api/v1/users", admin, 2, userEmails); len(all) != 4 || pages != 2 {
		t.Fatalf("users: %v in %d pages", all, pages)
	}
	if got, _ := pageOf(s, "/api/v1/users?status=invited", admin, 1, userEmails); joined(got) != "pending@example.com" {
		t.Fatalf("invited: %v", got)
	}
	if got, _ := pageOf(s, "/api/v1/users?role=admin", admin, 1, userEmails); len(got) != 1 {
		t.Fatalf("admins: %v", got)
	}
	if got, _ := pageOf(s, "/api/v1/users?search=example.com&status=active", admin, 1, userEmails); len(got) != 3 {
		t.Fatalf("search and status: %v", got)
	}
}

func listedRoleSlugs(p api.RoleListResponse) []string {
	out := []string{}
	for _, x := range p.Roles {
		out = append(out, x.Slug)
	}
	return out
}

// The built-in roles are the start of the paged sequence rather than an
// extra on the first page: a page can cross from them into the custom roles,
// a cursor can point into either part, and ?search= and totalCount cover both.
func TestRoleListIsOneSequence(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	for slug, name := range map[string]string{"zeta": "Zeta", "media-reader": "Media reader", "alpha": "Alpha"} {
		s.role(admin, map[string]any{"slug": slug, "name": name, "permissions": []map[string]any{}})
	}
	all, pages := pageOf(s, homelab+"/roles", admin, 3, listedRoleSlugs)
	if joined(all) != "admin member viewer no-access alpha media-reader zeta" || pages != 3 {
		t.Fatalf("sequence: %v in %d pages", all, pages)
	}
	// Two rows a page: the second page is the last two built-ins, the third
	// starts the custom ones.
	if got, pages := pageOf(s, homelab+"/roles", admin, 2, listedRoleSlugs); joined(got) != joined(all) || pages != 4 {
		t.Fatalf("pages of two: %v in %d", got, pages)
	}
	// At every page size, walking back crosses from the custom roles into the
	// built-ins: the row a previous page follows can be either.
	for limit := 1; limit <= 8; limit++ {
		if got, _ := pageOf(s, homelab+"/roles", admin, limit, listedRoleSlugs); joined(got) != joined(all) {
			t.Fatalf("limit %d: %v", limit, got)
		}
	}
	// A search matches a built-in's name ("Developer" is member) or slug, and
	// a custom role's.
	if got, _ := pageOf(s, homelab+"/roles?search=DEV", admin, 1, listedRoleSlugs); joined(got) != "member" {
		t.Fatalf("built-in by name: %v", got)
	}
	if got, pages := pageOf(s, homelab+"/roles?search=ER", admin, 2, listedRoleSlugs); joined(got) != "member viewer media-reader" || pages != 2 {
		t.Fatalf("across both parts: %v in %d pages", got, pages)
	}
	var bad httpx.ErrorResponse
	res := s.call(http.MethodGet, homelab+"/roles?limit=1001", admin, nil, &bad)
	errorCode(t, res, &bad, http.StatusBadRequest, "limit_invalid")
}

func membershipNames(p api.MembershipListResponse) []string {
	out := []string{}
	for _, m := range p.Memberships {
		switch {
		case m.User != nil:
			out = append(out, m.User.Name)
		case m.Identity != nil:
			out = append(out, m.Identity.Name)
		case m.Group != nil:
			out = append(out, m.Group.Slug)
		}
	}
	return out
}

// A project's memberships search the principal's name and filter by a role
// held directly or through a group, on the server and in the count.
func TestMembershipListSearchesAndFiltersByRole(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	danaID, _ := s.member(admin)
	erikID, _ := s.invited(admin, "erik@example.com", "Erik", "Steinke")
	machineID, _ := s.identity(admin)
	ops := s.group(admin, map[string]any{"name": "Operators", "slug": "ops"})
	s.addToGroup(admin, ops.ID, "user", erikID)
	s.role(admin, map[string]any{"slug": "reader", "name": "Reader", "permissions": []map[string]any{}})

	s.addMember(admin, "homelab", danaID, "viewer")
	s.addMember(admin, "homelab", erikID, "no-access")
	s.addMemberOfKind(admin, "homelab", "identity", machineID, "reader")
	s.addMemberOfKind(admin, "homelab", "group", ops.ID, "member")

	path := homelab + "/memberships"
	if all, pages := pageOf(s, path, admin, 2, membershipNames); len(all) != 5 || pages != 3 {
		t.Fatalf("everybody: %v in %d pages", all, pages)
	}
	for query, want := range map[string]string{
		"search=okafor":              "Dana Okafor",
		"search=ERIK%40":             "Erik Steinke",
		"search=jelly":               "jellyfin",
		"search=operat":              "ops", // a group's name
		"search=ops":                 "ops", // and its slug
		"role=viewer":                "Dana Okafor",
		"role=member":                "Erik Steinke ops", // through the group, and the group itself
		"role=reader":                "jellyfin",         // a custom role by its slug
		"role=reader&type=user":      "",
		"role=member&type=group":     "ops",
		"role=member&search=steinke": "Erik Steinke",
		"role=nonsense":              "",
		"role=custom":                "",
	} {
		if got, _ := pageOf(s, path+"?"+query, admin, 1, membershipNames); joined(got) != want {
			t.Errorf("%s: %v, want %q", query, got, want)
		}
	}
}

func folderNames(p api.FolderListResponse) []string {
	out := []string{}
	for _, x := range p.Folders {
		out = append(out, x.Name)
	}
	return out
}

func secretKeys(p api.SecretListResponse) []string {
	out := []string{}
	for _, x := range p.Secrets {
		out = append(out, x.Key)
	}
	return out
}

// Folder and secret listings and the export count what the caller may see
// under the same path, recursive and search as the rows.
func TestFolderAndSecretListsCount(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	for _, name := range []string{"jellyfin", "jellyseerr", "sonarr"} {
		if res := s.call(http.MethodPost, homelabFolders, admin, map[string]any{"path": "/", "name": name}, nil); res.StatusCode != http.StatusCreated {
			t.Fatalf("folder %s: %d", name, res.StatusCode)
		}
	}
	for _, key := range []string{"API_KEY", "DB_PASSWORD", "DB_USER", "PORT"} {
		if res := s.call(http.MethodPut, dev+"/secrets/jellyfin/"+key, admin, map[string]any{"value": "v"}, nil); res.StatusCode != http.StatusCreated {
			t.Fatalf("put %s: %d", key, res.StatusCode)
		}
	}
	if got, pages := pageOf(s, homelabFolders+"?path=/", admin, 2, folderNames); len(got) != 3 || pages != 2 {
		t.Fatalf("folders: %v in %d pages", got, pages)
	}
	if got, _ := pageOf(s, homelabFolders+"?path=/&search=JELLY", admin, 1, folderNames); joined(got) != "jellyfin jellyseerr" {
		t.Fatalf("folder search: %v", got)
	}
	if got, pages := pageOf(s, dev+"/secrets?path=/jellyfin", admin, 3, secretKeys); len(got) != 4 || pages != 2 {
		t.Fatalf("secrets: %v in %d pages", got, pages)
	}
	if got, _ := pageOf(s, dev+"/secrets?path=/&recursive=true&search=db_", admin, 1, secretKeys); joined(got) != "DB_PASSWORD DB_USER" {
		t.Fatalf("secret search: %v", got)
	}
	if got, pages := walk(s, http.MethodPost, dev+"/secrets:export", admin, api.ExportSecretsRequest{Paths: []string{"/jellyfin"}}, 1, exportKeys); len(got) != 4 || pages != 4 {
		t.Fatalf("export walk: %v in %d pages", got, pages)
	}
	if got, _ := pageOf(s, homelabFolders+"?path=/&recursive=true", admin, 1, folderNames); len(got) != 3 {
		t.Fatalf("recursive folders: %v", got)
	}
	var exp api.ExportSecretsResponse
	res := s.call(http.MethodPost, dev+"/secrets:export?limit=3", admin, api.ExportSecretsRequest{Paths: []string{"/jellyfin"}}, &exp)
	if res.StatusCode != http.StatusOK || len(exp.Secrets) != 3 || exp.TotalCount != 4 || exp.NextCursor == nil {
		t.Fatalf("export: %d %+v", res.StatusCode, exp)
	}
	res = s.call(http.MethodPost, dev+"/secrets:export?limit=3&cursor="+url.QueryEscape(*exp.NextCursor), admin, api.ExportSecretsRequest{Paths: []string{"/jellyfin"}}, &exp)
	if res.StatusCode != http.StatusOK || len(exp.Secrets) != 1 || exp.TotalCount != 4 || exp.NextCursor != nil {
		t.Fatalf("export page two: %d %+v", res.StatusCode, exp)
	}
}

// The privilege listings answer a count too.
func TestPrivilegeListsCount(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	danaID, _ := s.member(admin)
	erikID, _ := s.invited(admin, "erik@example.com", "Erik", "Steinke")
	s.grant(admin, danaID, nil)
	s.grant(admin, erikID, nil)
	var list api.InstancePrivilegeListResponse
	res := s.call(http.MethodGet, "/api/v1/instance/privileges?limit=1", admin, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Privileges) != 1 || list.TotalCount != 2 || list.NextCursor == nil {
		t.Fatalf("instance privileges: %d %+v", res.StatusCode, list)
	}
	if got, pages := pageOf(s, "/api/v1/instance/privileges", admin, 1, instancePrivilegeHolders); len(got) != 2 || pages != 2 {
		t.Fatalf("instance privileges walk: %v in %d pages", got, pages)
	}
	res = s.call(http.MethodGet, "/api/v1/instance/privileges?subjectId="+danaID, admin, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Privileges) != 1 || list.TotalCount != 1 {
		t.Fatalf("one holder's: %d %+v", res.StatusCode, list)
	}

	m := s.addMember(admin, "homelab", danaID, "viewer")
	s.grantPrivilege(m.ID, "one", readProd("/**"), nil)
	s.grantPrivilege(m.ID, "two", readProd("/**"), nil)
	s.grantPrivilege(m.ID, "three", readProd("/**"), nil)
	s.grantPrivilege(m.ID, "four", readProd("/**"), nil)
	for limit := 1; limit <= 4; limit++ {
		if got, _ := pageOf(s, homelab+"/memberships/"+m.ID+"/privileges", admin, limit, privilegeSlugs); len(got) != 4 {
			t.Fatalf("membership privileges at %d: %v", limit, got)
		}
	}
	var privileges api.PrivilegeListResponse
	res = s.call(http.MethodGet, homelab+"/memberships/"+m.ID+"/privileges?limit=2", admin, nil, &privileges)
	if res.StatusCode != http.StatusOK || len(privileges.Privileges) != 2 || privileges.TotalCount != 4 || privileges.NextCursor == nil {
		t.Fatalf("membership privileges: %d %+v", res.StatusCode, privileges)
	}
}

func exportKeys(p api.ExportSecretsResponse) []string {
	out := []string{}
	for _, x := range p.Secrets {
		out = append(out, x.Key)
	}
	return out
}

func instancePrivilegeHolders(p api.InstancePrivilegeListResponse) []string {
	out := []string{}
	for _, x := range p.Privileges {
		out = append(out, x.ID)
	}
	return out
}

func privilegeSlugs(p api.PrivilegeListResponse) []string {
	out := []string{}
	for _, x := range p.Privileges {
		out = append(out, x.Slug)
	}
	return out
}

func overviewRows(p api.OverviewResponse) []string {
	out := []string{}
	for _, f := range p.Folders {
		out = append(out, "folder:"+f.Name)
	}
	for _, k := range p.Keys {
		out = append(out, "key:"+k.Key)
	}
	return out
}

// cursorOf makes the cursor the server would have issued for a sort key, for
// a test that needs one past the end of a listing.
func cursorOf(key string) string { return base64.RawURLEncoding.EncodeToString([]byte(key)) }

// The overview's rows are folders then keys, and at every page size walking
// back through prevCursor crosses from the keys into the folders: the row a
// previous page follows is a key, or a folder counted back from the last one.
func TestSecretsOverviewWalksBack(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	tok := s.setup().Token
	s.project(tok, "homelab")
	const overview = "/api/v1/projects/homelab/secrets:overview?path=/api"
	for _, name := range []string{"cache", "db", "hooks"} {
		s.call(http.MethodPost, homelabFolders, tok, map[string]string{"path": "/api", "name": name}, nil)
	}
	for _, key := range []string{"API_KEY", "DB_HOST", "DB_PASS", "PORT"} {
		s.call(http.MethodPut, dev+"/secrets/api/"+key, tok, write("v"), nil)
	}
	s.call(http.MethodPut, "/api/v1/projects/homelab/environments/prod/secrets/api/PROD_ONLY", tok, write("v"), nil)

	all, _ := pageOf(s, overview, tok, 100, overviewRows)
	want := "folder:cache folder:db folder:hooks key:API_KEY key:DB_HOST key:DB_PASS key:PORT key:PROD_ONLY"
	if joined(all) != want {
		t.Fatalf("rows: %v", all)
	}
	for limit := 1; limit <= 9; limit++ {
		if got, _ := pageOf(s, overview, tok, limit, overviewRows); joined(got) != want {
			t.Fatalf("limit %d: %v", limit, got)
		}
	}
	// With a filter, the position counts the matching rows alone.
	for limit := 1; limit <= 3; limit++ {
		if got, _ := pageOf(s, overview+"&search=db", tok, limit, overviewRows); joined(got) != "folder:db key:DB_HOST key:DB_PASS" {
			t.Fatalf("search at %d: %v", limit, got)
		}
		if got, _ := pageOf(s, overview+"&env=dev&search=o", tok, limit, overviewRows); joined(got) != "folder:hooks key:DB_HOST key:PORT" {
			t.Fatalf("env and search at %d: %v", limit, got)
		}
	}

	// Past the last key: an empty page at the end, whose previous page is the
	// last rows, folders included when the page size reaches back that far.
	var ov api.OverviewResponse
	s.call(http.MethodGet, overview+"&limit=6&cursor="+cursorOf("k\x1fZZZ"), tok, nil, &ov)
	if len(ov.Folders)+len(ov.Keys) != 0 || ov.Offset != 8 || ov.TotalCount != 8 || ov.NextCursor != nil || ov.PrevCursor == nil {
		t.Fatalf("past the end: %+v", ov)
	}
	if back := fetchPage(s, http.MethodGet, overview, tok, nil, 6, *ov.PrevCursor, overviewRows); joined(back.rows) !=
		"folder:hooks key:API_KEY key:DB_HOST key:DB_PASS key:PORT key:PROD_ONLY" || back.info.Offset != 2 {
		t.Fatalf("back from past the end: %v %s", back.rows, showInfo(back.info))
	}
	// Past the last folder is the first key, the same page the folders'
	// own cursor leads to.
	past := fetchPage(s, http.MethodGet, overview, tok, nil, 2, cursorOf("f\x1fzzz"), overviewRows)
	if joined(past.rows) != "key:API_KEY key:DB_HOST" || past.info.Offset != 3 || past.info.PrevCursor == nil {
		t.Fatalf("past the folders: %v %s", past.rows, showInfo(past.info))
	}
	if back := fetchPage(s, http.MethodGet, overview, tok, nil, 2, *past.info.PrevCursor, overviewRows); joined(back.rows) != "folder:db folder:hooks" || back.info.Offset != 1 {
		t.Fatalf("back from past the folders: %v %s", back.rows, showInfo(back.info))
	}
}

// The start cursor, which the second page's prevCursor is, answers the first
// page exactly as no cursor does, on a listing in SQL and on the two-part
// sequences alike; a cursor past the end is an empty page that knows where
// it is and how to go back.
func TestStartCursorAndThePageAfterTheEnd(t *testing.T) {
	t.Parallel()
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	for _, name := range []string{"alpha", "bravo", "charlie", "delta"} {
		s.group(admin, map[string]any{"name": name})
	}
	s.role(admin, map[string]any{"slug": "reader", "name": "Reader", "permissions": []map[string]any{}})
	for _, path := range []string{"/api/v1/groups", homelab + "/roles", "/api/v1/projects/homelab/secrets:overview?path=/"} {
		var none, start map[string]any
		s.call(http.MethodGet, path+pick(strings.Contains(path, "?"), "&", "?")+"limit=2", admin, nil, &none)
		s.call(http.MethodGet, path+pick(strings.Contains(path, "?"), "&", "?")+"limit=2&cursor="+httpx.StartCursor, admin, nil, &start)
		if a, b := fmt.Sprint(none), fmt.Sprint(start); a != b {
			t.Errorf("%s: start cursor answered %s, no cursor %s", path, b, a)
		}
		if none["offset"] != float64(0) || none["prevCursor"] != nil {
			t.Errorf("%s: first page %v", path, none)
		}
	}

	var groups api.GroupListResponse
	s.call(http.MethodGet, "/api/v1/groups?limit=3&cursor="+cursorOf("zzz"), admin, nil, &groups)
	if len(groups.Groups) != 0 || groups.Offset != 4 || groups.TotalCount != 4 || groups.NextCursor != nil || groups.PrevCursor == nil {
		t.Fatalf("groups past the end: %+v", groups)
	}
	if back := fetchPage(s, http.MethodGet, "/api/v1/groups", admin, nil, 3, *groups.PrevCursor, listedGroupSlugs); joined(back.rows) != "bravo charlie delta" || back.info.Offset != 1 {
		t.Fatalf("back from past the end: %v %s", back.rows, showInfo(back.info))
	}
	// A filter narrows the position with the rows.
	s.call(http.MethodGet, "/api/v1/groups?search=l&limit=2&cursor="+cursorOf("bravo"), admin, nil, &groups)
	if joined(listedGroupSlugs(groups)) != "charlie delta" || groups.Offset != 1 || groups.PrevCursor == nil || *groups.PrevCursor != httpx.StartCursor {
		t.Fatalf("filtered: %+v", groups)
	}

	var roles api.RoleListResponse
	s.call(http.MethodGet, homelab+"/roles?limit=2&cursor="+cursorOf("c\x1f1\x1fzzz"), admin, nil, &roles)
	if len(roles.Roles) != 0 || roles.Offset != 5 || roles.TotalCount != 5 || roles.PrevCursor == nil {
		t.Fatalf("roles past the end: %+v", roles)
	}
	if back := fetchPage(s, http.MethodGet, homelab+"/roles", admin, nil, 2, *roles.PrevCursor, listedRoleSlugs); joined(back.rows) != "no-access reader" || back.info.Offset != 3 {
		t.Fatalf("roles back from past the end: %v %s", back.rows, showInfo(back.info))
	}
	// A built-in cursor with a slug the filter leaves out sits at the end of
	// the built-ins.
	s.call(http.MethodGet, homelab+"/roles?limit=2&search=read&cursor="+cursorOf("b\x1fadmin"), admin, nil, &roles)
	if joined(listedRoleSlugs(roles)) != "reader" || roles.Offset != 0 || roles.PrevCursor != nil {
		t.Fatalf("roles, a built-in the filter left out: %+v", roles)
	}
}

func pick(cond bool, yes, no string) string {
	if cond {
		return yes
	}
	return no
}
