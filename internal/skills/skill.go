package skills

import (
	"bytes"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/ziyan/teanode/internal/util/errorprefix"
)

// Skill is what one file declares. Only the header is read; the prose
// under it is for whoever opens the file.
type Skill struct {
	Name        string              `yaml:"name"`
	Description string              `yaml:"description"`
	Secrets     []*Secret           `yaml:"secrets"`
	Profiles    map[string]*Profile `yaml:"authenticationProfiles"`
	Tools       []*Tool             `yaml:"tools"`

	// Watches are what the agent looks at on its own, through this skill's
	// tools, to tell the person about what arrives (see watch.go).
	Watches []*Watch `yaml:"watches,omitempty"`

	// Prose is everything after the header, kept so that a person can be
	// shown what they installed.
	Prose string `yaml:"-"`
}

// Secret is a value the skill needs and does not carry: an operator fills
// it in, and steps reach it as {{secret:KEY}}.
type Secret struct {
	Key         string `yaml:"key"`
	Description string `yaml:"description"`

	// Scope says whose value it is. "operator" -- the default -- is one
	// value for the whole server, which is right for a thing the
	// deployment has: a camera system, a licence. "person" is a value of
	// each person's own, which is right for a credential that is theirs:
	// their account with a service, their own key. A skill's author
	// decides, because only they know which kind it is.
	Scope string `yaml:"scope,omitempty"`

	// Optional says what declares it can do without it: a source type
	// whose request sends nothing while the value is unset, such as a
	// public feed that also takes a token.
	Optional bool `yaml:"optional,omitempty"`
}

// The scopes a declared secret may have, and that an operator may impose
// on a whole skill. ScopeAsDeclared is no imposition: what the skill's
// author said about each secret stands.
const (
	ScopeAsDeclared = ""
	ScopeOperator   = "operator"
	ScopePerson     = "person"
)

// ForPerson says whether each person fills this one in themselves under
// the scope the operator settled on for the skill. An operator who has
// settled on one answers for every secret the skill declares; otherwise
// the skill's own declaration stands, secret by secret.
func (self *Secret) ForPerson(settled string) bool {
	switch strings.ToLower(strings.TrimSpace(settled)) {
	case ScopePerson:
		return true
	case ScopeOperator:
		return false
	}
	return strings.EqualFold(strings.TrimSpace(self.Scope), ScopePerson)
}

// SettledScope reads an operator's answer, or refuses one that is not an
// answer. Empty means they have not settled on one.
func SettledScope(scope string) (string, error) {
	switch settled := strings.ToLower(strings.TrimSpace(scope)); settled {
	case ScopeAsDeclared, ScopeOperator, ScopePerson:
		return settled, nil
	default:
		return "", fmt.Errorf("skills: %q is not who fills a skill's secrets in; say operator, person, or nothing to leave it to the skill", scope)
	}
}

// Profile is a way of authenticating that several steps share, so a token
// is written once in the file instead of on every step.
type Profile struct {
	Type     string `yaml:"type"`
	Token    string `yaml:"token"`
	Username string `yaml:"username"`
	Password string `yaml:"password"`
	Header   string `yaml:"header"`

	// The credential for an apiKey profile. The registry's own skills
	// write it as `value`; `key` is taken too, because the field used to
	// be called that and a skill may still say it.
	Key   string `yaml:"key"`
	Value string `yaml:"value"`
}

// Credential is the apiKey profile's value, whichever name it was
// written under.
func (self *Profile) Credential() string {
	if strings.TrimSpace(self.Value) != "" {
		return self.Value
	}
	return self.Key
}

// Tool is one tool the skill declares, which becomes one tool of the
// agent's catalog.
type Tool struct {
	Name        string         `yaml:"name"`
	Description string         `yaml:"description"`
	Type        string         `yaml:"type"`
	Parameters  map[string]any `yaml:"parameters"`
	Timeout     int            `yaml:"timeout"`

	// For a shell tool: the program and its arguments, never one string,
	// because a string invites the quoting to be got wrong.
	Command []string `yaml:"command"`

	// For an http tool: the request itself, in the same fields a step
	// uses. They are written out rather than embedded because a step and
	// a tool share four names, and YAML will not have the same key twice.
	Method   string            `yaml:"method"`
	URL      string            `yaml:"url"`
	Headers  map[string]string `yaml:"headers"`
	Body     any               `yaml:"body"`
	Auth     string            `yaml:"auth"`
	Result   string            `yaml:"result"`
	Select   map[string]string `yaml:"select"`
	MaxBytes int               `yaml:"maxBytes"`

	// For a workflow: the steps in order, or, when the tool routes on a
	// parameter, one list of steps per value of it.
	Steps       []*Step            `yaml:"steps"`
	ActionField string             `yaml:"actionField"`
	Actions     map[string][]*Step `yaml:"actions"`

	// AmountField names the integer parameter that holds what the call pays,
	// in the currency's minor unit (cents). It is what lets a person share
	// the tool with limits: the server reads the amount out of the arguments
	// before anything runs and holds it to them. A shared tool that declares
	// none always waits for its owner's approval, because the server cannot
	// tell what it would cost.
	AmountField string `yaml:"amountField"`

	// CurrencyField names the string parameter that holds the currency code
	// the amount is in. A limit is in one currency, so a call that does not
	// say which currency its amount is in cannot be held to it.
	CurrencyField string `yaml:"currencyField"`

	// AmountActions are the values of ActionField that carry an amount, for
	// a tool that routes: a payment tool whose "card" action names a price
	// and whose "url" action pays whatever an address asks. An action not
	// listed has no amount the server can read. Empty means every action of
	// a routing tool carries it.
	AmountActions []string `yaml:"amountActions"`

	// ScopedIDField names the string parameter that holds the identifier of
	// something an earlier call of the same share made, such as a spend
	// request. A shared call of such a tool is allowed only for an identifier
	// that appeared in the output of an earlier call of that share, and never
	// without one, so a listing of the owner's other requests is never shared.
	// A tool that declares none but has a parameter called spend_request_id is
	// held the same way, for a skill written before this existed.
	ScopedIDField string `yaml:"scopedIdField"`
}

// Request is an http tool read as the one step it is, so that a tool and
// a step are carried out by the same code.
func (self *Tool) Request() *Step {
	return &Step{
		Name: self.Name, Type: KindHTTP, Method: self.Method, URL: self.URL,
		Headers: self.Headers, Body: self.Body, Auth: self.Auth,
		Result: self.Result, Select: self.Select, MaxBytes: self.MaxBytes,
		Timeout: self.Timeout,
	}
}

// Step is one request or one command inside a tool.
type Step struct {
	Name     string            `yaml:"name"`
	Type     string            `yaml:"type"`
	Method   string            `yaml:"method"`
	URL      string            `yaml:"url"`
	Headers  map[string]string `yaml:"headers"`
	Body     any               `yaml:"body"`
	Auth     string            `yaml:"auth"`
	Result   string            `yaml:"result"`
	Select   map[string]string `yaml:"select"`
	MaxBytes int               `yaml:"maxBytes"`
	If       string            `yaml:"if"`
	Command  []string          `yaml:"command"`
	Timeout  int               `yaml:"timeout"`

	// Quiet keeps this step's answer out of the tool's, while leaving it
	// where later steps can still read it.
	//
	// A workflow that signs in first selects a token from the answer and
	// puts it in the next step's header. That token was going back to the
	// model with everything else, because a tool with more than one step
	// answers with all of them "so that the model sees the working" -- and
	// from there into the provider's request, the stored conversation and
	// the run shown on the dashboard. The working is worth seeing; a
	// credential is not part of it.
	Quiet bool `yaml:"quiet"`
}

// The kinds a tool or a step may be.
const (
	KindShell    = "shell"
	KindHTTP     = "http"
	KindWorkflow = "workflow"
)

// What a step asks to be made of what it fetched.
const (
	// ResultJSON parses the answer, so that steps after it can select
	// fields out of it; ResultText hands it over as it came.
	ResultJSON = "json"
	ResultText = "text"

	// ResultImage is a picture: it is kept beside the answer rather than
	// in it, and shown to the model and to the person as a picture. A
	// step that asked for text and was sent a JPEG would put several
	// hundred kilobytes of bytes-as-letters where the model reads.
	ResultImage = "image"

	// ResultFile is anything else made of bytes -- a clip, a document, an
	// archive. It is handed to the person as a file of the conversation
	// and never read here: what a model does with a video is give it to
	// the person's own programs, not watch it.
	ResultFile = "file"

	// maximumSecretKey is the width of the key column a person's own
	// values are kept in, and maximumSkillName the width of the name
	// column a skill is kept in. Anything longer would be cut short on
	// its way in and never match what the skill asks for, so it is
	// refused here instead, where the author can see why.
	maximumSecretKey = 200
	maximumSkillName = 64
)

var (
	// nameShape is what a skill and a tool may be called: lower-case
	// words joined by underscores, which is how every tool in the catalog
	// is named, with a hyphen allowed in a skill's own name because the
	// registry uses them.
	nameShape  = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	skillShape = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

	// reference is one {{...}} in a template.
	reference = regexp.MustCompile(`\{\{([^}]+)\}\}`)
)

// Doubled braces are a literal pair, the way they are in a format string.
//
// A skill talks to services whose own payloads are written in braces --
// Home Assistant's templates, a dashboard's queries, a webhook's body --
// and without this there is no way to send one: {{ states.light }} would be
// read as a value this skill was supposed to provide, and refused as one it
// has never heard of. So {{{{ and }}}} pass through as {{ and }}.
//
// They are hidden behind a byte that cannot appear in a skill before the
// references are read, and put back afterwards. Parse refuses a file
// carrying that byte, so nothing can arrive already wearing the disguise.
const (
	openMark  = "\x00{"
	closeMark = "\x00}"
)

// hideDoubled takes the escaped braces out of the way, so that what is left
// is only the references this skill is meant to fill in.
func hideDoubled(text string) string {
	if !strings.Contains(text, "{{{{") && !strings.Contains(text, "}}}}") {
		return text
	}
	text = strings.ReplaceAll(text, "{{{{", openMark)
	return strings.ReplaceAll(text, "}}}}", closeMark)
}

// showDoubled puts them back, as the single pair the service is to receive.
func showDoubled(text string) string {
	if !strings.Contains(text, "\x00") {
		return text
	}
	text = strings.ReplaceAll(text, openMark, "{{")
	return strings.ReplaceAll(text, closeMark, "}}")
}

// Parse reads one skill file and refuses anything it cannot carry out.
// Everything after this trusts what comes back, so the checking is done
// here and done strictly: a reference to a step that does not exist would
// otherwise become an empty string in an address, and a skill that quietly
// fetches the wrong thing is worse than one that will not install.
func Parse(content []byte) (*Skill, error) {
	// Nothing legible carries a zero byte, and the escape for doubled
	// braces hides them behind one -- so a file carrying one already could
	// otherwise smuggle a pair of braces past the check that every
	// reference in it is one this server can fill in.
	if bytes.IndexByte(content, 0) >= 0 {
		return nil, fmt.Errorf("skills: the file carries a zero byte, which nothing written for a person does")
	}
	header, prose, err := split(content)
	if err != nil {
		return nil, err
	}
	var skill Skill
	if err := yaml.Unmarshal(header, &skill); err != nil {
		return nil, fmt.Errorf("skills: the header is not readable: %w", err)
	}
	skill.Prose = prose
	if err := skill.validate(); err != nil {
		return nil, err
	}
	return &skill, nil
}

// split takes the YAML header out from between the first two lines that
// are exactly three dashes.
func split(content []byte) ([]byte, string, error) {
	text := strings.ReplaceAll(string(content), "\r\n", "\n")
	trimmed := strings.TrimLeft(text, "\n ")
	if !strings.HasPrefix(trimmed, "---\n") {
		return nil, "", fmt.Errorf("skills: the file does not begin with a --- header")
	}
	rest := trimmed[len("---\n"):]
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return nil, "", fmt.Errorf("skills: the --- header is never closed")
	}
	header := rest[:end]
	prose := strings.TrimLeft(rest[end+len("\n---"):], "-\n")
	return []byte(header), strings.TrimSpace(prose), nil
}

func (self *Skill) validate() error {
	if len(self.Name) > maximumSkillName {
		return fmt.Errorf("skills: the name %q is longer than %d characters", self.Name, maximumSkillName)
	}
	if !skillShape.MatchString(self.Name) {
		return fmt.Errorf("skills: %q is not a skill name: lower-case words, digits, underscores and hyphens", self.Name)
	}
	if strings.TrimSpace(self.Description) == "" {
		return fmt.Errorf("skills: %s has no description, which is what a person reads to decide about it", self.Name)
	}
	if len(self.Tools) == 0 {
		return fmt.Errorf("skills: %s declares no tools", self.Name)
	}
	known := map[string]bool{}
	for _, secret := range self.Secrets {
		// Trimmed here and nowhere else: a reference to it is trimmed
		// when it is read, and so is a key on its way into the table, so
		// a declaration with a stray space would name something nobody
		// could ever fill in.
		secret.Key = strings.TrimSpace(secret.Key)
		if secret.Key == "" {
			return fmt.Errorf("skills: %s declares a secret with no key", self.Name)
		}
		if len(secret.Key) > maximumSecretKey {
			return fmt.Errorf("skills: the secret key %q of %s is longer than %d characters", secret.Key, self.Name, maximumSecretKey)
		}
		if known[secret.Key] {
			return fmt.Errorf("skills: %s declares the secret %s twice, so there is no saying which scope it has", self.Name, secret.Key)
		}
		switch strings.ToLower(strings.TrimSpace(secret.Scope)) {
		case "", ScopeOperator, ScopePerson:
		default:
			return fmt.Errorf("skills: the secret %s of %s is scoped %q, which is not operator or person", secret.Key, self.Name, secret.Scope)
		}
		known[secret.Key] = true
	}
	for name, profile := range self.Profiles {
		switch profile.Type {
		case "bearer":
			if strings.TrimSpace(profile.Token) == "" {
				return fmt.Errorf("skills: the authentication %q of %s carries no token", name, self.Name)
			}
		case "basic":
			if strings.TrimSpace(profile.Username) == "" {
				return fmt.Errorf("skills: the authentication %q of %s carries no username", name, self.Name)
			}
		case "apiKey":
			if strings.TrimSpace(profile.Credential()) == "" {
				return fmt.Errorf("skills: the authentication %q of %s carries no value", name, self.Name)
			}
		default:
			return fmt.Errorf("skills: the authentication %q of %s is %q, which is not bearer, basic or apiKey", name, self.Name, profile.Type)
		}
		for _, value := range []string{profile.Token, profile.Username, profile.Password, profile.Key, profile.Value} {
			if err := self.checkSecrets(value, known); err != nil {
				return err
			}
		}
	}
	seen := map[string]bool{}
	for _, tool := range self.Tools {
		if !nameShape.MatchString(tool.Name) {
			return fmt.Errorf("skills: %q is not a tool name in %s: lower-case words joined by underscores", tool.Name, self.Name)
		}
		if seen[tool.Name] {
			return fmt.Errorf("skills: %s declares %s twice", self.Name, tool.Name)
		}
		seen[tool.Name] = true
		if err := self.validateTool(tool, known); err != nil {
			return err
		}
	}
	return self.validateWatches()
}

func (self *Skill) validateTool(tool *Tool, secrets map[string]bool) error {
	where := self.Name + "." + tool.Name
	if strings.TrimSpace(tool.Description) == "" {
		return fmt.Errorf("skills: %s has no description, which is what the model reads to decide whether to call it", where)
	}
	if tool.Parameters == nil {
		return fmt.Errorf("skills: %s declares no parameters; give it an empty object if it takes none", where)
	}
	if kind, _ := tool.Parameters["type"].(string); kind != "object" {
		return fmt.Errorf("skills: the parameters of %s are not an object", where)
	}
	// The schema is sent to a model service as JSON. YAML allows a
	// mapping key that is not a string, which JSON does not, and a schema
	// carrying one would fail to encode -- taking down every request from
	// every person on the server, not just this tool. It is refused here
	// instead, where it costs one install.
	if err := encodable(tool.Parameters); err != nil {
		return fmt.Errorf("skills: the parameters of %s cannot be sent to a model: %w", where, err)
	}
	available := parameterNames(tool.Parameters)
	if err := self.validateSharing(where, tool); err != nil {
		return err
	}
	switch tool.Type {
	case KindShell:
		if len(tool.Command) == 0 {
			return fmt.Errorf("skills: %s is a shell tool with no command", where)
		}
		if err := checkScripted(where, tool.Command); err != nil {
			return err
		}
		return self.checkList(where, tool.Command, available, nil, secrets)
	case KindHTTP:
		return self.checkStep(where, tool.Request(), available, nil, secrets)
	case KindWorkflow:
		if tool.ActionField != "" {
			if !available[tool.ActionField] {
				return fmt.Errorf("skills: %s routes on %q, which is not one of its parameters", where, tool.ActionField)
			}
			if len(tool.Actions) == 0 {
				return fmt.Errorf("skills: %s routes on %q but lists no actions", where, tool.ActionField)
			}
			names := make([]string, 0, len(tool.Actions))
			for action := range tool.Actions {
				names = append(names, action)
			}
			sort.Strings(names)
			for _, action := range names {
				if err := self.checkSteps(where+" "+action, tool.Actions[action], available, secrets); err != nil {
					return err
				}
			}
			return nil
		}
		return self.checkSteps(where, tool.Steps, available, secrets)
	}
	return fmt.Errorf("skills: %s is a %q tool, which is not shell, http or workflow", where, tool.Type)
}

// validateSharing refuses a tool whose declarations for sharing it name
// something that is not there, or the wrong sort of thing: the server reads
// an amount out of the arguments before money moves, and an amount it reads
// from the wrong place is worse than none.
func (self *Skill) validateSharing(where string, tool *Tool) error {
	if tool.AmountField == "" {
		switch {
		case tool.CurrencyField != "":
			return fmt.Errorf("skills: %s names a currencyField without an amountField", where)
		case len(tool.AmountActions) > 0:
			return fmt.Errorf("skills: %s names amountActions without an amountField", where)
		}
	} else {
		if parameterType(tool.Parameters, tool.AmountField) != "integer" {
			return fmt.Errorf("skills: the amountField %q of %s is not one of its integer parameters", tool.AmountField, where)
		}
		if tool.CurrencyField != "" && parameterType(tool.Parameters, tool.CurrencyField) != "string" {
			return fmt.Errorf("skills: the currencyField %q of %s is not one of its string parameters", tool.CurrencyField, where)
		}
		if len(tool.AmountActions) > 0 {
			if tool.ActionField == "" {
				return fmt.Errorf("skills: %s names amountActions but does not route on an actionField", where)
			}
			for _, action := range tool.AmountActions {
				if _, declared := tool.Actions[action]; !declared {
					return fmt.Errorf("skills: the amountActions of %s name %q, which is not one of its actions", where, action)
				}
			}
		}
		if tool.ScopedIDField != "" {
			return fmt.Errorf("skills: %s names both an amountField and a scopedIdField; a call is held to the one or to the other", where)
		}
	}
	if tool.ScopedIDField != "" && parameterType(tool.Parameters, tool.ScopedIDField) != "string" {
		return fmt.Errorf("skills: the scopedIdField %q of %s is not one of its string parameters", tool.ScopedIDField, where)
	}
	return nil
}

// parameterType is the JSON Schema type a tool declares for one parameter,
// or empty when it declares none.
func parameterType(parameters map[string]any, name string) string {
	properties, _ := parameters["properties"].(map[string]any)
	shape, _ := properties[name].(map[string]any)
	kind, _ := shape["type"].(string)
	return kind
}

func (self *Skill) checkSteps(where string, steps []*Step, available map[string]bool, secrets map[string]bool) error {
	if len(steps) == 0 {
		return fmt.Errorf("skills: %s is a workflow with no steps", where)
	}
	if len(steps) > mostSteps {
		return fmt.Errorf("skills: %s has %d steps, and %d is the most", where, len(steps), mostSteps)
	}
	earlier := map[string]bool{}
	for _, step := range steps {
		if !nameShape.MatchString(step.Name) {
			return fmt.Errorf("skills: %q is not a step name in %s", step.Name, where)
		}
		if earlier[step.Name] {
			return fmt.Errorf("skills: %s has two steps called %s", where, step.Name)
		}
		if err := self.checkStep(where+"."+step.Name, step, available, earlier, secrets); err != nil {
			return err
		}
		earlier[step.Name] = true
	}
	return nil
}

func (self *Skill) checkStep(where string, step *Step, available map[string]bool, earlier map[string]bool, secrets map[string]bool) error {
	if err := self.checkCondition(where, step.If, available, earlier, secrets); err != nil {
		return err
	}
	switch step.Type {
	case KindShell:
		if len(step.Command) == 0 {
			return fmt.Errorf("skills: the shell step %s has no command", where)
		}
		if err := checkScripted(where, step.Command); err != nil {
			return err
		}
		return self.checkList(where, step.Command, available, earlier, secrets)
	case KindHTTP:
		if strings.TrimSpace(step.URL) == "" {
			return fmt.Errorf("skills: the http step %s has no url", where)
		}
		if step.Auth != "" && self.Profiles[step.Auth] == nil {
			return fmt.Errorf("skills: the step %s authenticates as %q, which the skill does not declare", where, step.Auth)
		}
		// Where a credential is sent has to be settled by somebody at least
		// as trusted as the credential itself. A host written into the
		// skill is settled by its author; one from an operator's secret by
		// the operator. A host from a person's own secret is settled by
		// that person -- fine when everything travelling is theirs too,
		// and not fine when the operator's server-wide credential goes
		// with it, because then one person chooses where everybody's
		// credential is sent.
		if err := self.settledEnough(step); err != nil {
			return fmt.Errorf("skills: the step %s sends a credential to %w", where, err)
		}
		values := []string{step.URL, step.Method}
		for _, value := range step.Headers {
			values = append(values, value)
		}
		values = append(values, bodyStrings(step.Body)...)
		if err := self.checkList(where, values, available, earlier, secrets); err != nil {
			return err
		}
		switch step.Result {
		case "", ResultJSON, ResultText, ResultImage, ResultFile:
		default:
			return fmt.Errorf("skills: the step %s asks for a %q result, which is not json, text, image or file", where, step.Result)
		}
		if len(step.Select) > 0 && step.Result != ResultJSON {
			return fmt.Errorf("skills: the step %s selects from its answer without asking for json", where)
		}
		return nil
	}
	return fmt.Errorf("skills: the step %s is a %q step, which is not http or shell", where, step.Type)
}

// checkCondition refuses an if this cannot carry out, and checks the names
// in it. A name that stands for nothing at run time is empty rather than
// an error, so the names are checked but not required here.
func (self *Skill) checkCondition(where, condition string, available map[string]bool, earlier map[string]bool, secrets map[string]bool) error {
	if strings.TrimSpace(condition) == "" {
		return nil
	}
	left, operator, right, err := ReadCondition(condition)
	if err != nil {
		return fmt.Errorf("skills: the if of %s: %w", where, err)
	}
	sides := []string{left}
	if operator != "" {
		sides = append(sides, right)
	}
	for _, side := range sides {
		for _, match := range reference.FindAllStringSubmatch(hideDoubled(side), -1) {
			if err := self.checkReference(where, strings.TrimSpace(match[1]), available, earlier, secrets); err != nil {
				return err
			}
		}
	}
	return nil
}

// interpreters run a script given on the command line, with the flag each
// one takes it under.
var interpreters = map[string]string{
	"sh": "-c", "bash": "-c", "dash": "-c", "ash": "-c", "zsh": "-c", "ksh": "-c",
	"python": "-c", "python3": "-c", "ruby": "-e", "perl": "-e", "node": "-e",
}

// checkScripted refuses a value put inside a script.
//
// Every part of a command is quoted before it is run, so a value cannot
// become a second command -- unless the part it lands in is not a command but
// a script, and something else is about to interpret it. `sh -c "curl {{url}}"`
// quotes the whole script as one argument, and whatever the value carries is
// then read as shell by the sh that receives it. The quoting is exactly as
// sound as the assumption that no part is a script, and nothing was checking
// that assumption.
//
// The safe form passes the value as an argument instead, where the script
// names it positionally and the shell never parses it:
//
//	command: [sh, -c, 'curl -- "$1"', --, '{{url}}']
func checkScripted(where string, command []string) error {
	if len(command) == 0 {
		return nil
	}
	program := command[0]
	if cut := strings.LastIndex(program, "/"); cut >= 0 {
		program = program[cut+1:]
	}
	flag, interpreted := interpreters[program]
	if !interpreted {
		return nil
	}
	for at := 1; at < len(command)-1; at++ {
		if command[at] != flag {
			continue
		}
		// The argument after the flag is the script itself. Anything
		// further along is an argument to it, which is the safe form.
		if reference.MatchString(hideDoubled(command[at+1])) {
			return fmt.Errorf(
				"skills: %s puts a value inside the script it hands to %s, where %s reads it as code rather than as text; pass it as an argument after the script and name it positionally there",
				where, program, program)
		}
		return nil
	}
	return nil
}

func (self *Skill) checkList(where string, values []string, available map[string]bool, earlier map[string]bool, secrets map[string]bool) error {
	for _, value := range values {
		for _, match := range reference.FindAllStringSubmatch(hideDoubled(value), -1) {
			if err := self.checkReference(where, strings.TrimSpace(match[1]), available, earlier, secrets); err != nil {
				return err
			}
		}
	}
	return nil
}

// FilterJSON is the one filter a reference may carry after a bar. It
// writes the value as JSON rather than as text, so that a number or a
// true goes into a body unquoted.
const FilterJSON = "json"

// SplitReference takes a reference apart into the name and its filter.
func SplitReference(reference string) (string, string) {
	name, filter, found := strings.Cut(reference, "|")
	if !found {
		return strings.TrimSpace(reference), ""
	}
	return strings.TrimSpace(name), strings.TrimSpace(filter)
}

// checkReference is where a skill that would have quietly fetched the
// wrong thing is stopped: every {{...}} must name a parameter of this
// tool, a value an earlier step selected, or a declared secret.
func (self *Skill) checkReference(where, reference string, available map[string]bool, earlier map[string]bool, secrets map[string]bool) error {
	name, filter := SplitReference(reference)
	if filter != "" && filter != FilterJSON {
		return fmt.Errorf("skills: %s writes %q through the filter %q, and json is the only one", where, name, filter)
	}
	switch {
	case strings.HasPrefix(name, "secret:"):
		key := strings.TrimSpace(strings.TrimPrefix(name, "secret:"))
		if !secrets[key] {
			return fmt.Errorf("skills: %s uses the secret %q, which the skill does not declare", where, key)
		}
	case strings.HasPrefix(name, "steps."):
		parts := strings.SplitN(strings.TrimPrefix(name, "steps."), ".", 2)
		if len(parts) != 2 {
			return fmt.Errorf("skills: %s refers to %q, which names no value of a step", where, name)
		}
		if earlier == nil || !earlier[parts[0]] {
			return fmt.Errorf("skills: %s uses %q before the step %s has run", where, name, parts[0])
		}
	default:
		if !available[name] {
			return fmt.Errorf("skills: %s uses %q, which is not one of its parameters", where, name)
		}
	}
	return nil
}

func (self *Skill) checkSecrets(value string, secrets map[string]bool) error {
	for _, match := range reference.FindAllStringSubmatch(hideDoubled(value), -1) {
		name := strings.TrimSpace(match[1])
		if !strings.HasPrefix(name, "secret:") {
			continue
		}
		key := strings.TrimSpace(strings.TrimPrefix(name, "secret:"))
		if !secrets[key] {
			return fmt.Errorf("skills: %s authenticates with the secret %q, which it does not declare", self.Name, key)
		}
	}
	return nil
}

// settledEnough refuses a step whose host is chosen by somebody less
// trusted than the credential it carries.
func (self *Skill) settledEnough(step *Step) error {
	carried := self.secretsSent(step)
	if step.Auth != "" {
		if profile := self.Profiles[step.Auth]; profile != nil {
			carried = append(carried, secretsIn(profile.Token, profile.Username, profile.Password, profile.Key, profile.Value)...)
		}
	}
	if len(carried) == 0 {
		return nil
	}
	// The host may be written in, or come from a secret -- but only from
	// one whose owner is at least as trusted as everything being sent.
	mine := map[string]bool{}
	for _, secret := range self.PersonalSecrets(ScopeAsDeclared) {
		mine[secret.Key] = true
	}
	anyOperator := false
	for _, key := range carried {
		if !mine[key] {
			anyOperator = true
		}
	}
	for _, key := range secretsIn(step.URL) {
		if mine[key] && anyOperator {
			return errorprefix.Errorf("skills: a host each person names for themselves, %q, while carrying a credential of the operator's; scope them the same way", "{{secret:"+key+"}}")
		}
	}
	return settledHost(step.URL)
}

// secretsSent are the keys of every secret this step puts on the wire: in
// the address, a header, or the body.
func (self *Skill) secretsSent(step *Step) []string {
	values := []string{step.URL}
	for _, value := range step.Headers {
		values = append(values, value)
	}
	values = append(values, bodyStrings(step.Body)...)
	return secretsIn(values...)
}

// secretsIn are the secret keys named anywhere in these templates.
func secretsIn(values ...string) []string {
	var keys []string
	for _, value := range values {
		for _, match := range reference.FindAllStringSubmatch(hideDoubled(value), -1) {
			name, _ := SplitReference(strings.TrimSpace(match[1]))
			if key, found := strings.CutPrefix(name, "secret:"); found {
				keys = append(keys, strings.TrimSpace(key))
			}
		}
	}
	return keys
}

// settledHost refuses an address whose host is chosen by whoever calls the
// tool. Everything after the host may be templated freely; the host itself
// must be written into the skill or come from a secret. A host taken from
// a parameter would let a caller name their own and be handed the
// operator's credential. Which secrets may settle it is settledEnough's
// question, not this one's.
func settledHost(address string) error {
	address = strings.TrimSpace(address)
	scheme, rest, found := strings.Cut(address, "://")
	if !found {
		rest, scheme = address, ""
	}
	if unsettled(scheme) {
		return errorprefix.Errorf("skills: an address it is given rather than one it knows")
	}
	authority := rest
	if cut := strings.IndexAny(rest, "/?#"); cut >= 0 {
		authority = rest[:cut]
	}
	if unsettled(authority) {
		return errorprefix.Errorf("skills: a host chosen by whoever calls it, %q; write the host into the skill, or take it from a secret the operator sets", authority)
	}
	return nil
}

// unsettled says whether a piece of an address carries a reference that is
// not a secret.
func unsettled(piece string) bool {
	for _, match := range reference.FindAllStringSubmatch(hideDoubled(piece), -1) {
		name, _ := SplitReference(strings.TrimSpace(match[1]))
		if !strings.HasPrefix(name, "secret:") {
			return true
		}
	}
	return false
}

// encodable says whether a value read from YAML can be written as JSON.
// A mapping with a key that is not a string is the one thing YAML takes
// and JSON does not.
func encodable(value any) error {
	switch typed := value.(type) {
	case map[string]any:
		for name, inner := range typed {
			if err := encodable(inner); err != nil {
				return errorprefix.Errorf("skills: %s: %w", name, err)
			}
		}
	case map[any]any:
		return errorprefix.Errorf("skills: a name in it is not written as text")
	case []any:
		for index, inner := range typed {
			if err := encodable(inner); err != nil {
				return errorprefix.Errorf("skills: [%d]: %w", index, err)
			}
		}
	}
	return nil
}

// parameterNames is what a tool's schema says it takes.
func parameterNames(parameters map[string]any) map[string]bool {
	names := map[string]bool{}
	properties, _ := parameters["properties"].(map[string]any)
	for name := range properties {
		names[name] = true
	}
	return names
}

// bodyStrings is every string anywhere in a step's body, which is where a
// reference can hide as well as in the address.
func bodyStrings(body any) []string {
	switch typed := body.(type) {
	case string:
		return []string{typed}
	case map[string]any:
		var values []string
		for _, value := range typed {
			values = append(values, bodyStrings(value)...)
		}
		return values
	case []any:
		var values []string
		for _, value := range typed {
			values = append(values, bodyStrings(value)...)
		}
		return values
	}
	return nil
}

// PersonalSecrets are the keys of this skill that each person fills in
// themselves, in the order the skill declares them, under the scope the
// operator settled on.
func (self *Skill) PersonalSecrets(settled string) []*Secret {
	var mine []*Secret
	for _, secret := range self.Secrets {
		if secret.ForPerson(settled) {
			mine = append(mine, secret)
		}
	}
	return mine
}

// SecretsFor are the keys of the secrets one tool of this skill actually
// uses: in its own request, in the steps it runs, and in whatever
// authentication profile any of them names. A skill's other tools may
// want other keys, and this one must not be held back waiting for them.
func (self *Skill) SecretsFor(toolName string) []string {
	tool := self.Tool(toolName)
	if tool == nil {
		return nil
	}
	steps := []*Step{{
		URL: tool.URL, Headers: tool.Headers, Body: tool.Body,
		Auth: tool.Auth, Command: tool.Command,
	}}
	steps = append(steps, tool.Steps...)
	for _, routed := range tool.Actions {
		steps = append(steps, routed...)
	}
	seen := map[string]bool{}
	var keys []string
	for _, step := range steps {
		found := self.secretsSent(step)
		found = append(found, secretsIn(step.Command...)...)
		if profile := self.Profiles[step.Auth]; profile != nil {
			found = append(found, secretsIn(profile.Token, profile.Username, profile.Password, profile.Key, profile.Value)...)
		}
		for _, key := range found {
			if !seen[key] {
				seen[key] = true
				keys = append(keys, key)
			}
		}
	}
	return keys
}
