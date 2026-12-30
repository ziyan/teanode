package ingest

import (
	"fmt"
	"strings"

	"github.com/ziyan/teanode/internal/computer"
	"github.com/ziyan/teanode/internal/db"
	"github.com/ziyan/teanode/internal/models"
)

// ComponentFactKey is the key of the line on a component's page that says
// where in its checkout it is. It is also what marks a page under a
// checkout as one this code made: a page the person filed there has no
// such line, and is never made dormant here.
const ComponentFactKey = "component"

// componentPage is one component of a checkout and the page it is kept on.
type componentPage struct {
	pagePath  string
	component computer.RepositoryComponent
}

// componentPages is where each component of a checkout is kept: a page
// under the checkout's own, named after the component's directory, or
// after its name when it is a module built from the whole checkout. The
// tree says the component is part of the checkout, so no part_of link is
// written. Two components that would share a page keep the first.
func componentPages(checkoutPath string, profile *computer.RepositoryProfile) []componentPage {
	var pages []componentPage
	isTaken := map[string]bool{}
	for _, component := range profile.Components {
		segment := component.Path
		if segment == "" {
			segment = component.Name
		}
		pagePath := models.JoinPath(checkoutPath, segment)
		if pagePath == checkoutPath || isTaken[pagePath] {
			continue
		}
		isTaken[pagePath] = true
		pages = append(pages, componentPage{pagePath: pagePath, component: component})
	}
	return pages
}

// ecosystemNouns is what a component of each ecosystem is called.
var ecosystemNouns = map[string]string{
	computer.EcosystemGo:      "a Go module",
	computer.EcosystemNpm:     "an npm package",
	computer.EcosystemPython:  "a Python package",
	computer.EcosystemCargo:   "a Rust crate",
	computer.EcosystemCMake:   "a CMake project",
	computer.EcosystemJhbuild: "a jhbuild module",
}

// componentOpening is the first thing a new component's page says, until
// the night writes a better one from what is learned about it.
func componentOpening(checkoutName string, component computer.RepositoryComponent) string {
	noun := ecosystemNouns[component.Ecosystem]
	if noun == "" {
		noun = "a component"
	}
	if component.Path == "" {
		return fmt.Sprintf("%s, %s built from %s.", component.Name, noun, checkoutName)
	}
	return fmt.Sprintf("%s, %s in %s of %s.", component.Name, noun, component.Path, checkoutName)
}

// ComponentLine is the keyed line on a component's page: where it is and
// what builds it.
func ComponentLine(checkoutName string, component computer.RepositoryComponent) string {
	if component.Path == "" {
		return fmt.Sprintf("A module of %s, built by %s.", checkoutName, component.File)
	}
	return fmt.Sprintf("A part of %s, in %s, built by %s.", checkoutName, component.Path, component.File)
}

// ComponentLocationOf reads ComponentLine back: the component's
// directory in its checkout, empty for a module built from the whole
// checkout, and the build file that makes it; false for any other words.
func ComponentLocationOf(text string) (string, string, bool) {
	text = strings.TrimSuffix(text, ".")
	builtBy := strings.LastIndex(text, ", built by ")
	if builtBy <= 0 {
		return "", "", false
	}
	buildFile, before := text[builtBy+len(", built by "):], text[:builtBy]
	switch {
	case strings.HasPrefix(before, "A module of "):
		return "", buildFile, buildFile != ""
	case strings.HasPrefix(before, "A part of "):
		at := strings.LastIndex(before, ", in ")
		if at <= 0 {
			return "", "", false
		}
		return before[at+len(", in "):], buildFile, buildFile != ""
	}
	return "", "", false
}

// fileCheckoutComponents keeps a page for each component of a checkout,
// under the checkout's page, and makes dormant the pages of components it
// no longer has. It answers with the pages a component would be kept on
// that were left alone, being somebody else's.
//
// A page already there is left as it is but for coming back from dormant:
// its opening may be the night's, or the person's, and either is better
// than the one line a build file gives. Dormant rather than deleted when a
// component goes, the way the night treats what it takes off the index:
// the page may carry what somebody learned about it, and a component
// moved back keeps that.
//
// A page there that this code did not make -- one the person or the night
// filed under the checkout, which carries no "component" line -- is not
// taken over: its kind, its sleep and its facts are theirs. An empty
// folder the tree made on the way to a deeper page is the one exception;
// it holds nothing to take.
func fileCheckoutComponents(tx db.Transaction, agentId, checkoutName string, checkout *models.AgentNode, profile *computer.RepositoryProfile) ([]string, error) {
	wanted := componentPages(checkout.Path, profile)
	isWanted := make(map[string]bool, len(wanted))
	var leftAlone []string
	for _, page := range wanted {
		isWanted[page.pagePath] = true
		node, err := tx.GetAgentNode(agentId, page.pagePath)
		if err != nil {
			return nil, err
		}
		if node != nil {
			isComponent, err := isComponentPage(tx, agentId, node)
			if err != nil {
				return nil, err
			}
			if !isComponent {
				leftAlone = append(leftAlone, page.pagePath)
				continue
			}
		}
		switch {
		case node == nil:
			node, err = tx.PutAgentNode(&models.AgentNode{
				AgentID: agentId, Path: page.pagePath, Kind: models.NodeProject,
				Name: page.component.Name, Summary: componentOpening(checkoutName, page.component),
			})
		case node.Dormant || node.Kind == models.NodeFolder:
			revived := *node
			revived.Dormant, revived.Kind = false, models.NodeProject
			if strings.TrimSpace(revived.Summary) == "" {
				revived.Summary = componentOpening(checkoutName, page.component)
			}
			node, err = tx.PutAgentNode(&revived)
		}
		if err != nil {
			return nil, err
		}
		if err := PutKeyedRepositoryFact(tx, agentId, node.ID, ComponentFactKey,
			ComponentLine(checkoutName, page.component), profile.Head); err != nil {
			return nil, err
		}
	}
	children, err := tx.ListAgentNodeChildren(agentId, checkout.ID)
	if err != nil {
		return nil, err
	}
	for _, child := range children {
		if isWanted[child.Path] || child.Dormant {
			continue
		}
		// The line stays on the page put away: it is where the component
		// was, and it is what marks the page as this code's when the
		// component comes back.
		hasLine, _, err := componentLineOn(tx, agentId, child)
		if err != nil {
			return nil, err
		}
		if !hasLine {
			continue // not a page this code made
		}
		dormant := *child
		dormant.Dormant = true
		if _, err := tx.PutAgentNode(&dormant); err != nil {
			return nil, err
		}
	}
	return leftAlone, nil
}

// isComponentPage says whether a page is one fileCheckoutComponents made:
// it carries the keyed "component" line, dormant or not, or it is an
// empty folder.
func isComponentPage(tx db.Transaction, agentId string, node *models.AgentNode) (bool, error) {
	hasLine, factCount, err := componentLineOn(tx, agentId, node)
	if err != nil || hasLine {
		return hasLine, err
	}
	return node.Kind == models.NodeFolder && factCount == 0 && strings.TrimSpace(node.Summary) == "", nil
}

// componentLineOn says whether a page carries the keyed "component" line,
// and how many facts it has, dormant ones included.
func componentLineOn(tx db.Transaction, agentId string, node *models.AgentNode) (bool, int, error) {
	facts, err := tx.ListAgentFacts(agentId, node.ID, true, 100)
	if err != nil {
		return false, 0, err
	}
	for _, fact := range facts {
		if key, isKeyed := RepositoryKeyOf(fact); isKeyed && key == ComponentFactKey {
			return true, len(facts), nil
		}
	}
	return false, len(facts), nil
}

// RepositoryKeyOf is the key a fact computed from a profile carries as the
// quote of its repository evidence, and false for a fact that has none.
func RepositoryKeyOf(fact *models.AgentFact) (string, bool) {
	for _, evidence := range fact.Evidence {
		if evidence.Kind == models.EvidenceRepository && evidence.Quote != "" {
			return evidence.Quote, true
		}
	}
	return "", false
}

// PutKeyedRepositoryFact writes one computed line on a page under its key,
// changing the words of the fact that already carries the key rather than
// adding another, as fileRepository does for a checkout's own lines.
func PutKeyedRepositoryFact(tx db.Transaction, agentId, nodeId, key, text, head string) error {
	facts, err := tx.ListAgentFacts(agentId, nodeId, true, 100)
	if err != nil {
		return err
	}
	evidence := []models.Evidence{{Kind: models.EvidenceRepository, ID: head, Quote: key}}
	var kept *models.AgentFact
	for _, fact := range facts {
		if factKey, found := RepositoryKeyOf(fact); !found || factKey != key {
			continue
		}
		if kept != nil {
			// A second line under one key is one too many.
			if err := tx.DeleteAgentFact(agentId, fact.ID); err != nil {
				return err
			}
			continue
		}
		kept = fact
	}
	if kept == nil {
		_, err := tx.AddAgentFact(&models.AgentFact{
			AgentID: agentId, NodeID: nodeId, Kind: models.FactPlain, Text: text, Evidence: evidence,
		})
		return err
	}
	if kept.Text == text {
		return nil
	}
	_, err = tx.UpdateAgentFact(agentId, kept.ID, func(fact *models.AgentFact) error {
		fact.Text = text
		fact.Evidence = evidence
		return nil
	})
	return err
}
