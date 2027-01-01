package apigraph

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
)

// authorizing are the helpers that establish the caller may do a thing. Every
// one of them refuses when there is no operator.
var authorizing = map[string]bool{
	"requireSignedIn":         true,
	"RequireSignedIn":         true,
	"RequirePermission":       true,
	"requirePermission":       true,
	"requireAnyPermission":    true,
	"RequireAnyPermission":    true,
	"RequireManagement":       true,
	"requireManagement":       true,
	"requireDomainPermission": true,
	"RequireDomainPermission": true,
	// Resolves a domain filter into the domains to query, and refuses a caller
	// who holds the permission over none of them on the way.
	"domainsToList": true,
	"DomainsToList": true,
	// requireSignedIn, then agent:observe or agent:act: reading every
	// person's agent conversations and runs.
	"requireObserver": true,

	// requireSignedIn, plus the account it resolved to. Anything about a
	// person rather than about the server needs the account itself.
	"requireAccount": true,
	"RequireAccount": true,
	// requireAgentPerson, plus the phone, refused unless it is the
	// caller's.
	"requirePhone": true,
	// requireAccount, plus the passkey, which it refuses unless it belongs to
	// that account.
	"requireOwnPasskey": true,
	// The row, refused unless the caller may manage its domain.
	"requireAlias":      true,
	"requireCredential": true,
	// Whoever may see the roles or groups.
	"requireRoleReader":  true,
	"requireGroupReader": true,
	// A message the caller may see, and a mailbox, folder or items they own.
	"requireReadableMail": true,
	"RequireReadableMail": true,
	"requireMailbox":      true,
	"RequireMailbox":      true,
	"requireFolder":       true,
	"requireItems":        true,
	"RequireItems":        true,
	// requirePermission(agent:use), plus the caller's agent, which the Ask
	// operations all need and none of which may run without.
	"RequireAgentPerson": true,
	"requireAgentPerson": true,
	// requireAgentPerson, kept with the worker for onTeam, which answers with
	// its refusal before anything runs.
	"requireCodingPerson": true,
	// Recording evidence needs agent:use and the caller's account even when
	// that account does not currently have an enabled agent.
	// requirePermission(shopping:use), plus the caller's account; every
	// list and item is then checked by GetShoppingListAccess.
	"shoppingPerson": true,
	// shoppingPerson plus requireAgentPerson: the shopping work a model does
	// needs agent:use and an active agent as well as shopping:use.
	"shoppingAgentPerson":   true,
	"recordingAccount":      true,
	"recordingSpeakerOwner": true,
	// The same agent permission check in a short transaction, with current
	// account state loaded for HTTP query execution.
	"RequireRecallPerson": true,
	"requireRecallPerson": true,
	// The mailbox holding a draft, refused unless the caller owns it.
	"requireDraftOwner": true,
	// requirePermission(contacts:use), plus the caller's account; and the
	// address book or the contact, each refused unless it is theirs; and the
	// same for what they may use, which includes the books of their circles.
	"requireAddressBookPerson": true,
	"requireOwnAddressBook":    true,
	"requireUsableAddressBook": true,
	"ownContact":               true,
	"usableContact":            true,
	// requirePermission(calendar:use), plus the caller's account; and the
	// calendar, refused unless it is theirs. Everything about an event goes
	// through its calendar, so there is no third helper here: an event is
	// named within a calendar and the calendar is checked first.
	"requireCalendarPerson": true,
	"RequireCalendarPerson": true,
	"requireOwnCalendar":    true,
	// requireSignedIn and the calendar service, without calendar:use: for
	// listing and ending the shares a person made, which they may do after
	// the permission was taken from their role. The calendar is then refused
	// unless it is theirs.
	"requireCalendarShareEnder": true,
	// requireSignedIn and the caller's account, without the permission of any
	// kind: for ending the shares a person made of location, Health, photo
	// albums, memory pages, skills, recordings and finance accounts, which
	// they may do after the permission was taken from their role. Each
	// operation then deletes only rows the caller owns.
	"requireShareOwner": true,
	"RequireShareOwner": true,
	// A person who may use the agent area (agent:use), which finance needs, and
	// who is not their agent: requireFinanceReader for reading what others
	// share and listing one's own shares, requireFinanceSharer, with the agent
	// on as well, for starting or changing a share.
	"requireFinanceReader": true,
	"requireFinanceSharer": true,
	// The photo service is on, requirePermission(photos:use), and the
	// caller's account. Every photo is read through the owner's id.
	"requirePhotosPerson": true,
	// requirePhotosPerson, then the photo or the album the caller reaches
	// (their own, a circle's they are in, or shared with them), at the level
	// the operation needs; anything else is not found.
	"requirePhotoReader":           true,
	"requirePhotoAlbumReader":      true,
	"requirePhotoAlbumContributor": true,
	"requirePhotoAlbumManager":     true,
	// requireSignedIn, then the account whose picture it is: the caller's own,
	// or another's only with user:manage.
	"requireAvatarOwner": true,
	// requirePermission(circle:use), plus the caller's account; the circle,
	// refused unless the caller is in it; and the same for an admin of it.
	"RequireCirclePerson": true,
	"requireCirclePerson": true,
	"requireCircleMember": true,
	"RequireCircleMember": true,
	"requireCircleAdmin":  true,
	"RequireCircleAdmin":  true,
	// requirePermission(location:use), plus the caller's account. Whose
	// location a call is about is then settled by ReachLocation, the one
	// place that decides.
	"RequireLocationPerson": true,
	// requirePermission(health:use), plus the caller's account. Whose Health a
	// call is about, and which categories of it, is then settled by
	// Reach, the one place that decides.
	"RequireHealthPerson":  true,
	"requireJournalPerson": true,
	// requirePermission(passwords:use), plus the caller's account. What an
	// item is, and whom it reaches, is then settled by the database, which
	// answers not found for anything that is not the caller's or shared with
	// them.
	"requirePasswordsPerson": true,
	// requirePermission(circle:use), plus the caller's account and its agent,
	// made switched off for a person who has none; the chat their
	// conversation is for, refused unless the caller is, or was, in it; and
	// the same for a message of one.
	"requireChatPerson":  true,
	"requireChatMember":  true,
	"requireChatMessage": true,
	// requireChatPerson, then a call in a chat the caller has a conversation
	// for; the going one also refuses a call that ended.
	"requireChatCall":      true,
	"requireGoingChatCall": true,
	// The caller for the operations on conversations, which a chat shares with
	// a conversation with the agent: circle:use for a chat, agent:use and an
	// agent that is on for any other, settled once the conversation is known
	// by requireConversationUse.
	"RequireConversationPerson": true,
	"requireConversationPerson": true,
	// requireItems(mail:read), plus the invitation the message carried --
	// which is nothing at all unless the caller may read that mailbox.
	"invitationFor": true,
}

// unauthenticated are the operations that must work before the caller is
// anybody, with the reason each one is safe.
var unauthenticated = map[string]string{
	// You cannot be an operator before logging in.
	"Login": "exchanges a password for a session; refuses a wrong one",
	// Reports who you are. Telling an anonymous caller that they are anonymous
	// discloses nothing, and the dashboard needs it to decide what to render.
	"GetSession": "reports whether the caller is authenticated",
	// Clearing a cookie you already hold needs no permission.
	"Logout": "clears the session cookie",
	// Claims a server that has nobody. Refuses once an account exists.
	"CreateFirstAccount": "claims a server with no account; refuses once one exists",
	// Signing in with a passkey, which is the same position as Login: you
	// cannot be an operator before you have signed in. The challenge is minted
	// for nobody in particular and says nothing about who has an account here,
	// and the assertion is refused unless it verifies against a stored public
	// key.
	"BeginPasskeyAssertion":  "mints a WebAuthn challenge for whoever is signing in",
	"FinishPasskeyAssertion": "exchanges a signed challenge for a session; refuses one that does not verify",
}

// TestEveryOperationAuthorizes is what makes it safe for the GraphQL endpoint
// to be reachable without a session.
//
// Authorization lives in the resolvers, not in the routing, because logging in
// has to happen at the same endpoint as everything else. That is only sound
// while every resolver actually checks. This reads the source and fails when
// one does not, so adding an operation that forgets is a failing test rather
// than a quiet hole through which anybody on the internet reads the mail.
func TestEveryOperationAuthorizes(t *testing.T) {
	t.Parallel()
	findings, checked, err := inspectResolverAuthorizations(".", schemaOperations(buildSchemaForValidation(t)))
	if err != nil {
		t.Fatal(err)
	}
	for _, finding := range findings {
		t.Error(finding)
	}
	if checked < 40 {
		t.Errorf("only found %d resolvers, which is too few; the test is not looking where it thinks", checked)
	}
	t.Logf("checked %d resolvers", checked)
}

func TestResolverAuthorizationGuardRejectsUncoveredOperation(t *testing.T) {
	t.Parallel()
	fixtureDirectory := filepath.Join("testdata", "unauthorized")
	written, err := os.ReadFile(filepath.Join(fixtureDirectory, "schema_operations.txt"))
	if err != nil {
		t.Fatal(err)
	}
	findings, _, err := inspectResolverAuthorizations(fixtureDirectory, map[string]bool{strings.TrimSpace(string(written)): true})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(findings, "\n")
	if !strings.Contains(joined, "ReadInventedRecord does not authorize the caller") ||
		!strings.Contains(joined, "ReadInventedRecord is not covered by the schema") ||
		!strings.Contains(joined, "ReadInventedSchemaOperation has no scanned resolver") ||
		!strings.Contains(joined, "empty has no covered resolver operations") {
		t.Fatalf("the fixture escaped the resolver guard: %v", findings)
	}
}

func schemaOperations(schema graphql.Schema) map[string]bool {
	operations := make(map[string]bool)
	for _, surface := range []*graphql.Object{schema.QueryType(), schema.MutationType(), schema.SubscriptionType()} {
		if surface == nil {
			continue
		}
		for operation := range surface.Fields() {
			operations[operation] = true
		}
	}
	return operations
}

func inspectResolverAuthorizations(root string, operations map[string]bool) ([]string, int, error) {
	fileSet := token.NewFileSet()
	var findings []string
	checked := 0
	packageMethods := make(map[string]int)
	seenOperations := make(map[string]bool)
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkError error) error {
		if walkError != nil {
			return walkError
		}
		if entry.IsDir() {
			if path != root && (entry.Name() == "testdata" || strings.HasPrefix(entry.Name(), ".")) {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		relativeDirectory, err := filepath.Rel(root, filepath.Dir(path))
		if err != nil {
			return err
		}
		if relativeDirectory != "." {
			if _, hasPackage := packageMethods[relativeDirectory]; !hasPackage {
				packageMethods[relativeDirectory] = 0
			}
		}
		file, err := parser.ParseFile(fileSet, path, nil, 0)
		if err != nil {
			return err
		}
		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || !function.Name.IsExported() || function.Recv == nil {
				continue
			}
			if relativeDirectory == "." && !isGraphResolver(function) {
				continue
			}
			if function.Name.Name == "AddRoutes" && relativeDirectory == "." {
				continue
			}
			if relativeDirectory != "." {
				packageMethods[relativeDirectory]++
			}
			checked++
			operation := function.Name.Name
			seenOperations[operation] = true
			if relativeDirectory != "." && !operations[operation] {
				findings = append(findings, operation+" is not covered by the schema")
			}
			if reason, ok := unauthenticated[operation]; ok {
				if callsAuthorizing(function) && operation != "ChangePassword" {
					findings = append(findings, operation+" is listed as unauthenticated ("+reason+") but does authorize; remove it from the list")
				}
				continue
			}
			if !callsAuthorizing(function) {
				findings = append(findings, operation+" does not authorize the caller. Every resolver must call one of the require helpers, because the GraphQL endpoint is reachable without a session. If it is genuinely safe to leave open, add it to unauthenticated with the reason.")
			}
		}
		return nil
	})
	if err != nil {
		return nil, 0, err
	}
	for directory, count := range packageMethods {
		if count == 0 {
			findings = append(findings, directory+" has no covered resolver operations")
		}
	}
	for operation := range operations {
		if !seenOperations[operation] {
			findings = append(findings, operation+" has no scanned resolver")
		}
	}
	return findings, checked, nil
}

// isGraphResolver reports whether a function is an exported method on *graph,
// which is what the schema is built from.
func isGraphResolver(function *ast.FuncDecl) bool {
	if function.Recv == nil || len(function.Recv.List) != 1 {
		return false
	}
	pointer, ok := function.Recv.List[0].Type.(*ast.StarExpr)
	if !ok {
		return false
	}
	identifier, ok := pointer.X.(*ast.Ident)
	if !ok || identifier.Name != "graph" {
		return false
	}
	return function.Name.IsExported()
}

// callsAuthorizing reports whether a function body calls one of the helpers,
// anywhere, including inside a nested closure.
func callsAuthorizing(function *ast.FuncDecl) bool {
	found := false
	ast.Inspect(function, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		if authorizing[selector.Sel.Name] {
			found = true
			return false
		}
		return true
	})
	return found
}
