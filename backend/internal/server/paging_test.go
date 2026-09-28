package server

import (
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/hearthkey/hearthkey-backend/internal/httpx"
)

// pageOf follows a list route to its end, limit rows at a time, and returns
// how many pages it took and the totalCount each page answered. Every page
// must answer the same total, whatever the cursor.
func pageOf[T any](s *dbServer, path, token string, limit int, rows func(T) []string) ([]string, int) {
	s.t.Helper()
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	var all []string
	total, pages, cursor := -1, 0, ""
	for {
		q := path + sep + "limit=" + strconv.Itoa(limit)
		if cursor != "" {
			q += "&cursor=" + url.QueryEscape(cursor)
		}
		var page T
		res := s.call(http.MethodGet, q, token, nil, &page)
		if res.StatusCode != http.StatusOK {
			s.t.Fatalf("GET %s: %d", q, res.StatusCode)
		}
		pages++
		all = append(all, rows(page)...)
		info := pageInfo(page)
		if total != -1 && info.TotalCount != total {
			s.t.Fatalf("GET %s: totalCount %d, earlier pages said %d", q, info.TotalCount, total)
		}
		total = info.TotalCount
		if info.NextCursor == nil {
			break
		}
		cursor = *info.NextCursor
		if pages > 50 {
			s.t.Fatalf("GET %s: no end in sight", path)
		}
	}
	if total != len(all) {
		s.t.Fatalf("GET %s: totalCount %d, but the pages held %d rows: %v", path, total, len(all), all)
	}
	return all, pages
}

// pageInfo reads the shared fields of any list response.
func pageInfo(page any) httpx.PageInfo {
	switch p := page.(type) {
	case ProjectListResponse:
		return p.PageInfo
	case IdentityListResponse:
		return p.PageInfo
	case GroupListResponse:
		return p.PageInfo
	case GroupMemberListResponse:
		return p.PageInfo
	case RoleListResponse:
		return p.PageInfo
	case MembershipListResponse:
		return p.PageInfo
	case UserListResponse:
		return p.PageInfo
	case FolderListResponse:
		return p.PageInfo
	case SecretListResponse:
		return p.PageInfo
	}
	panic("pageInfo: not a list response")
}

func projectSlugs(p ProjectListResponse) []string {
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

func identityNames(p IdentityListResponse) []string {
	out := []string{}
	for _, x := range p.Identities {
		out = append(out, x.Name)
	}
	return out
}

// GET /identities pages in name order, counts, searches, and refuses a bad
// limit and a bad cursor like every other list.
func TestIdentityListPages(t *testing.T) {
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

func listedGroupSlugs(p GroupListResponse) []string {
	out := []string{}
	for _, x := range p.Groups {
		out = append(out, x.Slug)
	}
	return out
}

func memberNames(p GroupMemberListResponse) []string {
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

func userEmails(p UserListResponse) []string {
	out := []string{}
	for _, x := range p.Users {
		out = append(out, x.Email)
	}
	return out
}

// GET /users answers totalCount under its filters.
func TestUserListCounts(t *testing.T) {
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

func listedRoleSlugs(p RoleListResponse) []string {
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

func membershipNames(p MembershipListResponse) []string {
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

func folderNames(p FolderListResponse) []string {
	out := []string{}
	for _, x := range p.Folders {
		out = append(out, x.Name)
	}
	return out
}

func secretKeys(p SecretListResponse) []string {
	out := []string{}
	for _, x := range p.Secrets {
		out = append(out, x.Key)
	}
	return out
}

// Folder and secret listings and the export count what the caller may see
// under the same path, recursive and search as the rows.
func TestFolderAndSecretListsCount(t *testing.T) {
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
	var exp ExportResponse
	res := s.call(http.MethodPost, dev+"/secrets:export?limit=3", admin, ExportRequest{Paths: []string{"/jellyfin"}}, &exp)
	if res.StatusCode != http.StatusOK || len(exp.Secrets) != 3 || exp.TotalCount != 4 || exp.NextCursor == nil {
		t.Fatalf("export: %d %+v", res.StatusCode, exp)
	}
	res = s.call(http.MethodPost, dev+"/secrets:export?limit=3&cursor="+url.QueryEscape(*exp.NextCursor), admin, ExportRequest{Paths: []string{"/jellyfin"}}, &exp)
	if res.StatusCode != http.StatusOK || len(exp.Secrets) != 1 || exp.TotalCount != 4 || exp.NextCursor != nil {
		t.Fatalf("export page two: %d %+v", res.StatusCode, exp)
	}
}

// The privilege listings answer a count too.
func TestPrivilegeListsCount(t *testing.T) {
	s := newDBServer(t)
	admin := s.setup().Token
	s.project(admin, "homelab")
	danaID, _ := s.member(admin)
	erikID, _ := s.invited(admin, "erik@example.com", "Erik", "Steinke")
	s.grant(admin, danaID, nil)
	s.grant(admin, erikID, nil)
	var list InstancePrivilegeListResponse
	res := s.call(http.MethodGet, "/api/v1/instance/privileges?limit=1", admin, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Privileges) != 1 || list.TotalCount != 2 || list.NextCursor == nil {
		t.Fatalf("instance privileges: %d %+v", res.StatusCode, list)
	}
	res = s.call(http.MethodGet, "/api/v1/instance/privileges?subjectId="+danaID, admin, nil, &list)
	if res.StatusCode != http.StatusOK || len(list.Privileges) != 1 || list.TotalCount != 1 {
		t.Fatalf("one holder's: %d %+v", res.StatusCode, list)
	}

	m := s.addMember(admin, "homelab", danaID, "viewer")
	s.grantPrivilege(m.ID, "one", readProd("/**"), nil)
	s.grantPrivilege(m.ID, "two", readProd("/**"), nil)
	s.grantPrivilege(m.ID, "three", readProd("/**"), nil)
	var privileges PrivilegeListResponse
	res = s.call(http.MethodGet, homelab+"/memberships/"+m.ID+"/privileges?limit=2", admin, nil, &privileges)
	if res.StatusCode != http.StatusOK || len(privileges.Privileges) != 2 || privileges.TotalCount != 3 || privileges.NextCursor == nil {
		t.Fatalf("membership privileges: %d %+v", res.StatusCode, privileges)
	}
}
