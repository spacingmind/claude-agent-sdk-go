// Package claudecode is a native Go client for Claude Code's headless
// programmatic mode: it spawns the `claude` CLI with
// --output-format/--input-format stream-json and speaks its newline-
// delimited JSON wire protocol directly, including the control-request
// permission handshake. It is not the Agent Client Protocol -- Claude Code
// has its own wire format, distinct from ACP's JSON-RPC envelope.
package claudecode

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const defaultCloseGracePeriod = 5 * time.Second

// Option configures a Client constructed by New.
type Option func(*options)

type systemPromptKind int

const (
	// systemPromptPlain covers both "unset" (Python sends --system-prompt
	// "" then) and a plain string prompt.
	systemPromptPlain systemPromptKind = iota
	systemPromptFile
	systemPromptPresetAppend
)

type systemPrompt struct {
	kind   systemPromptKind
	value  string
	append string
}

// toolsKind discriminates the tools option's wire forms: unset produces no
// flag, a preset produces `--tools default`, and a list produces
// `--tools <comma-joined>` (or `--tools ""` when empty).
type toolsKind int

const (
	toolsPreset toolsKind = iota
	toolsList
)

type toolsConfig struct {
	kind toolsKind
	list []string
}

type thinkingKind int

const (
	thinkingAdaptive thinkingKind = iota
	thinkingEnabled
	thinkingDisabled
)

type thinkingConfig struct {
	kind         thinkingKind
	budgetTokens int
	display      string
}

// skillsConfig captures the two wire forms of the skills option: an
// explicit list of skill names, or the "all" sentinel (which sends no
// "skills" key on initialize but still triggers allowedTools and
// setting-sources defaulting).
type skillsConfig struct {
	all  bool
	list []string
}

// AgentDefinition configures one named subagent, sent to the CLI in the
// initialize control request's "agents" payload. Field names map to
// Python's already-camelCase wire keys; zero-value fields are omitted.
type AgentDefinition struct {
	Description     string   `json:"description,omitempty"`
	Prompt          string   `json:"prompt,omitempty"`
	Tools           []string `json:"tools,omitempty"`
	DisallowedTools []string `json:"disallowedTools,omitempty"`
	Model           string   `json:"model,omitempty"`
	Skills          []string `json:"skills,omitempty"`
	Memory          string   `json:"memory,omitempty"`
	McpServers      []string `json:"mcpServers,omitempty"`
	InitialPrompt   string   `json:"initialPrompt,omitempty"`
	MaxTurns        int      `json:"maxTurns,omitempty"`
	Background      bool     `json:"background,omitempty"`
	Effort          string   `json:"effort,omitempty"`
	PermissionMode  string   `json:"permissionMode,omitempty"`
}

// SandboxSettings is the "sandbox" subtree of the CLI's --settings value.
// Pointer/omitempty throughout so an unset field never appears on the wire.
type SandboxSettings struct {
	Enabled                   *bool                    `json:"enabled,omitempty"`
	AutoAllowBashIfSandboxed  *bool                    `json:"autoAllowBashIfSandboxed,omitempty"`
	ExcludedCommands          []string                 `json:"excludedCommands,omitempty"`
	AllowUnsandboxedCommands  *bool                    `json:"allowUnsandboxedCommands,omitempty"`
	Network                   *SandboxNetworkConfig    `json:"network,omitempty"`
	IgnoreViolations          *SandboxIgnoreViolations `json:"ignoreViolations,omitempty"`
	EnableWeakerNestedSandbox *bool                    `json:"enableWeakerNestedSandbox,omitempty"`
}

// SandboxNetworkConfig is the "network" subtree of SandboxSettings.
type SandboxNetworkConfig struct {
	AllowedDomains          []string `json:"allowedDomains,omitempty"`
	DeniedDomains           []string `json:"deniedDomains,omitempty"`
	AllowManagedDomainsOnly *bool    `json:"allowManagedDomainsOnly,omitempty"`
	AllowUnixSockets        *bool    `json:"allowUnixSockets,omitempty"`
	AllowAllUnixSockets     *bool    `json:"allowAllUnixSockets,omitempty"`
	AllowLocalBinding       *bool    `json:"allowLocalBinding,omitempty"`
	AllowMachLookup         *bool    `json:"allowMachLookup,omitempty"`
	HTTPProxyPort           *int     `json:"httpProxyPort,omitempty"`
	SOCKSProxyPort          *int     `json:"socksProxyPort,omitempty"`
}

// SandboxIgnoreViolations is the "ignoreViolations" subtree of
// SandboxSettings.
type SandboxIgnoreViolations struct {
	File    []string `json:"file,omitempty"`
	Network []string `json:"network,omitempty"`
}

type options struct {
	permissionMode   string
	permissionPolicy PermissionPolicy
	logWriter        io.Writer
	cliPath          string
	extraEnv         []string
	closeGracePeriod time.Duration

	systemPrompt            *systemPrompt
	tools                   *toolsConfig
	allowedTools            []string
	maxTurns                int
	maxBudgetUSD            *float64
	disallowedTools         []string
	taskBudget              *int
	model                   string
	fallbackModel           string
	betas                   []string
	permissionPromptTool    string
	settings                string
	addDirs                 []string
	mcpConfig               string
	sdkMcpServerList        []*SdkMcpServer
	includePartial          bool
	includeHookEvents       bool
	strictMcpConfig         bool
	settingSources          []string
	settingSourcesSet       bool
	pluginDirs              []string
	extraArgs               map[string]*string
	thinking                *thinkingConfig
	maxThinkingTokens       *int
	effort                  string
	jsonSchema              string
	env                     []string
	clientApp               *string
	hooks                   map[HookEvent][]HookMatcher
	agents                  map[string]AgentDefinition
	skills                  *skillsConfig
	sandbox                 *SandboxSettings
	enableFileCheckpointing bool

	continueConversation bool
	resume               string
	sessionID            string
	forkSession          bool
	resumeSessionAt      string
	resumeDropsTurn      *string
}

// WithPermissionMode sets the CLI's --permission-mode flag (e.g. "default",
// "acceptEdits", "bypassPermissions", "plan"). Even with a mode set, the CLI
// can still send can_use_tool control requests for decisions the mode
// doesn't cover -- see WithPermissionPolicy.
func WithPermissionMode(mode string) Option {
	return func(o *options) { o.permissionMode = mode }
}

// WithPermissionPolicy sets the policy that decides can_use_tool control
// requests the CLI sends mid-turn.
func WithPermissionPolicy(p PermissionPolicy) Option {
	return func(o *options) { o.permissionPolicy = p }
}

// WithLogWriter directs the CLI subprocess's stderr to w.
func WithLogWriter(w io.Writer) Option {
	return func(o *options) { o.logWriter = w }
}

// WithCLIPath overrides the "claude" binary looked up on PATH, e.g. to
// point at a specific install.
func WithCLIPath(path string) Option {
	return func(o *options) { o.cliPath = path }
}

// WithSystemPrompt sets the system prompt to a plain string, sent as
// --system-prompt <prompt>. Passing "" matches the Python SDK's
// unset-prompt wire form (--system-prompt "").
func WithSystemPrompt(prompt string) Option {
	return func(o *options) {
		o.systemPrompt = &systemPrompt{kind: systemPromptPlain, value: prompt}
	}
}

// WithSystemPromptFile sets the system prompt from a file, sent as
// --system-prompt-file <path>.
func WithSystemPromptFile(path string) Option {
	return func(o *options) {
		o.systemPrompt = &systemPrompt{kind: systemPromptFile, value: path}
	}
}

// WithAppendSystemPrompt appends to the CLI's preset system prompt, sent as
// --append-system-prompt <text>.
func WithAppendSystemPrompt(text string) Option {
	return func(o *options) {
		o.systemPrompt = &systemPrompt{kind: systemPromptPresetAppend, append: text}
	}
}

// WithTools restricts the session to the named tools, sent as
// --tools <a,b,c>. An empty list sends --tools "" (no tools at all) --
// distinct from not calling WithTools, which omits the flag.
func WithTools(tools ...string) Option {
	return func(o *options) {
		o.tools = &toolsConfig{kind: toolsList, list: tools}
	}
}

// WithDefaultToolsPreset selects the CLI's default tools preset, sent as
// --tools default.
func WithDefaultToolsPreset() Option {
	return func(o *options) { o.tools = &toolsConfig{kind: toolsPreset} }
}

// WithAllowedTools pre-approves the named tools, sent as
// --allowedTools <a,b,c>. Only sent when non-empty.
func WithAllowedTools(tools ...string) Option {
	return func(o *options) { o.allowedTools = tools }
}

// WithMaxTurns caps the agentic loop at n turns, sent as --max-turns <n>.
// Only sent when n > 0.
func WithMaxTurns(n int) Option {
	return func(o *options) { o.maxTurns = n }
}

// WithMaxBudgetUSD caps per-run spend at n dollars, sent as
// --max-budget-usd <n>. Variadic so an explicit 0 is sent (matching the
// Python SDK's "is not None" condition) while leaving it unset omits the
// flag.
func WithMaxBudgetUSD(n ...float64) Option {
	return func(o *options) {
		if len(n) > 0 {
			o.maxBudgetUSD = &n[0]
		}
	}
}

// WithDisallowedTools blocks the named tools, sent as
// --disallowedTools <a,b,c>. Only sent when non-empty.
func WithDisallowedTools(tools ...string) Option {
	return func(o *options) { o.disallowedTools = tools }
}

// WithTaskBudget sets an API-side token budget, sent as
// --task-budget <n>. Variadic so an explicit 0 is distinguishable from
// unset.
func WithTaskBudget(n ...int) Option {
	return func(o *options) {
		if len(n) > 0 {
			o.taskBudget = &n[0]
		}
	}
}

// WithModel selects the model, sent as --model <name>. Only sent when
// non-empty.
func WithModel(name string) Option {
	return func(o *options) { o.model = name }
}

// WithFallbackModel sets the fallback model, sent as
// --fallback-model <name>. Only sent when non-empty.
func WithFallbackModel(name string) Option {
	return func(o *options) { o.fallbackModel = name }
}

// WithBetas opts into named beta behaviors, sent as --betas <a,b,c>. Only
// sent when non-empty.
func WithBetas(betas ...string) Option {
	return func(o *options) { o.betas = betas }
}

// WithPermissionPromptTool names a tool that handles permission prompts,
// sent as --permission-prompt-tool <name>. Only sent when non-empty.
func WithPermissionPromptTool(name string) Option {
	return func(o *options) { o.permissionPromptTool = name }
}

// WithSettings passes settings through to the CLI, sent as
// --settings <json-or-path>. Raw string passthrough: the value is either a
// settings JSON string or a path to a settings file; the CLI
// distinguishes them itself. Only sent when non-empty.
func WithSettings(settings string) Option {
	return func(o *options) { o.settings = settings }
}

// WithAddDirs grants the CLI access to additional working directories,
// sending --add-dir <dir> once per entry.
func WithAddDirs(dirs ...string) Option {
	return func(o *options) { o.addDirs = dirs }
}

// WithMCPConfig configures external MCP servers (stdio/sse/http), sent as
// --mcp-config <json-or-path>. Raw string passthrough: either a JSON
// string of the {"mcpServers": {...}} shape or a path to an MCP config
// file. In-process SDK servers (Python's type "sdk") are not supported
// here.
func WithMCPConfig(config string) Option {
	return func(o *options) { o.mcpConfig = config }
}

// WithSDKMcpServer registers an in-process MCP server whose tools the
// CLI's model can call, tunneled as mcp_message control requests. At New()
// time the server contributes a {"type":"sdk","name":...} entry to
// --mcp-config. Registering two servers with the same name is a New()
// error, not a silent overwrite. When combined with an inline-JSON
// WithMCPConfig value the two mcpServers maps are merged (SDK entries win
// on name collision); a file-path WithMCPConfig value cannot be merged
// with and errors at New() time.
func WithSDKMcpServer(server *SdkMcpServer) Option {
	return func(o *options) { o.sdkMcpServerList = append(o.sdkMcpServerList, server) }
}

// WithIncludePartialMessages enables partial message streaming
// (assistant deltas), adding --include-partial-messages. Absent by
// default.
func WithIncludePartialMessages() Option {
	return func(o *options) { o.includePartial = true }
}

// WithIncludeHookEvents surfaces hook lifecycle events in the message
// stream, adding --include-hook-events. Absent by default.
func WithIncludeHookEvents() Option {
	return func(o *options) { o.includeHookEvents = true }
}

// WithStrictMCPConfig restricts MCP servers to those in --mcp-config,
// ignoring user/project config files, adding --strict-mcp-config. Absent
// by default.
func WithStrictMCPConfig() Option {
	return func(o *options) { o.strictMcpConfig = true }
}

// WithSettingSources restricts which settings sources the CLI loads,
// sent as --setting-sources=<a,b,c> (equals-joined so the value can never
// be parsed as a separate flag). Not calling this option omits the flag
// entirely -- the CLI's own default applies.
func WithSettingSources(sources ...string) Option {
	return func(o *options) {
		o.settingSources = sources
		o.settingSourcesSet = true
	}
}

// WithPluginDirs loads local plugins, sending --plugin-dir <path> once per
// entry.
func WithPluginDirs(dirs ...string) Option {
	return func(o *options) { o.pluginDirs = dirs }
}

// WithExtraArgs passes raw flags through to the CLI. Each map entry sends
// --<key> alone when its value is nil (a boolean flag) or
// --<key> <value> (two tokens) otherwise -- except that a dash-leading
// value uses the equals form --<key>=<value> so it can never be parsed as
// a separate flag, mirroring the Python SDK's argv-injection guard.
func WithExtraArgs(args map[string]*string) Option {
	return func(o *options) { o.extraArgs = args }
}

// WithAdaptiveThinking enables adaptive thinking, sending
// --thinking adaptive.
func WithAdaptiveThinking() Option {
	return func(o *options) { o.thinking = &thinkingConfig{kind: thinkingAdaptive} }
}

// WithAdaptiveThinkingAndDisplay enables adaptive thinking plus a thinking
// display mode, sending --thinking adaptive --thinking-display <mode>.
func WithAdaptiveThinkingAndDisplay(display string) Option {
	return func(o *options) {
		o.thinking = &thinkingConfig{kind: thinkingAdaptive, display: display}
	}
}

// WithThinkingBudget enables thinking with a fixed token budget, sending
// --max-thinking-tokens <n>.
func WithThinkingBudget(n int) Option {
	return func(o *options) {
		o.thinking = &thinkingConfig{kind: thinkingEnabled, budgetTokens: n}
	}
}

// WithThinkingBudgetAndDisplay enables thinking with a fixed token budget
// plus a display mode, sending --max-thinking-tokens <n>
// --thinking-display <mode>.
func WithThinkingBudgetAndDisplay(n int, display string) Option {
	return func(o *options) {
		o.thinking = &thinkingConfig{kind: thinkingEnabled, budgetTokens: n, display: display}
	}
}

// WithDisabledThinking turns thinking off entirely, sending
// --thinking disabled.
func WithDisabledThinking() Option {
	return func(o *options) { o.thinking = &thinkingConfig{kind: thinkingDisabled} }
}

// WithMaxThinkingTokens sets the deprecated standalone thinking budget,
// sending --max-thinking-tokens <n>. Ignored when a With*Thinking* option
// is also set -- the explicit thinking config takes precedence, matching
// the Python SDK.
func WithMaxThinkingTokens(n int) Option {
	return func(o *options) { o.maxThinkingTokens = &n }
}

// WithEffort sets the effort level, sent as --effort <level>. Values are
// one of low/medium/high/xhigh/max but are passed through unvalidated.
// Only sent when non-empty.
func WithEffort(level string) Option {
	return func(o *options) { o.effort = level }
}

// WithJSONSchema requests structured output conforming to the given JSON
// schema, sent as --json-schema <json>. Raw string passthrough.
func WithJSONSchema(schema string) Option {
	return func(o *options) { o.jsonSchema = schema }
}

// WithEnv sets additional environment variables on the CLI subprocess,
// layered on top of the inherited environment (last-wins). The inherited
// CLAUDECODE variable is always stripped, and CLAUDE_CODE_ENTRYPOINT is
// set to "sdk-go" unless the supplied vars already set it. Entries use
// the KEY=VALUE form of os.Environ; later entries win over earlier ones.
func WithEnv(env ...string) Option {
	return func(o *options) { o.env = env }
}

// WithClientApp identifies the application using the SDK through
// CLAUDE_AGENT_SDK_CLIENT_APP. It overrides inherited and WithEnv values;
// an empty app explicitly sets the variable to an empty value.
func WithClientApp(app string) Option {
	return func(o *options) { o.clientApp = &app }
}

// WithHooks registers hook callbacks per HookEvent. Matchers registered on
// the same event fire concurrently when the CLI invokes more than one for
// that event -- callback dispatch already runs each inbound control
// request in its own goroutine, so no additional concurrency handling is
// needed here.
func WithHooks(hooks map[HookEvent][]HookMatcher) Option {
	return func(o *options) { o.hooks = hooks }
}

// WithAgents registers named subagent definitions, sent to the CLI in the
// initialize control request's "agents" payload (omitted entirely when no
// agents are registered).
func WithAgents(agents map[string]AgentDefinition) Option {
	return func(o *options) { o.agents = agents }
}

// WithSkills enables the named skills. Besides carrying the list in the
// initialize request's "skills" payload, it auto-configures two other
// things (matching the Python SDK's _apply_skills_defaults): each skill
// gains a "Skill(<name>)" entry in --allowedTools, and --setting-sources
// defaults to "user,project" unless WithSettingSources was called
// explicitly.
func WithSkills(skills ...string) Option {
	return func(o *options) { o.skills = &skillsConfig{list: skills} }
}

// WithAllSkills enables every available skill: no "skills" key is sent on
// initialize (Python's "all" literal sends nothing), but the defaulting
// side effects still apply -- a single "Skill" entry is added to
// --allowedTools and --setting-sources defaults to "user,project" unless
// set explicitly.
func WithAllSkills() Option {
	return func(o *options) { o.skills = &skillsConfig{all: true} }
}

// WithSandbox merges the given sandbox settings into --settings as a
// "sandbox" key: parsed-and-merged with an inline-JSON WithSettings value
// (sandbox wins on collision), or emitted alone when WithSettings wasn't
// called. A non-JSON WithSettings value (a file path) cannot be merged
// with and errors at New() time.
func WithSandbox(s SandboxSettings) Option {
	return func(o *options) { o.sandbox = &s }
}

// WithEnableFileCheckpointing sets
// CLAUDE_CODE_ENABLE_SDK_FILE_CHECKPOINTING=true on the CLI subprocess
// (merged via the same env path as WithEnv; a caller-supplied WithEnv
// value for this key still wins). Note: this alone does not populate
// UserMessage.UUID values to pass to RewindFiles -- callers also need
// WithExtraArgs(map[string]*string{"replay-user-messages": nil}), which
// exists independently (matching the Python reference's split between the
// two settings). It is deliberately not auto-added here.
func WithEnableFileCheckpointing() Option {
	return func(o *options) { o.enableFileCheckpointing = true }
}

// WithContinueConversation resumes the most recent conversation in the
// CLI's local session store, adding --continue.
func WithContinueConversation() Option {
	return func(o *options) { o.continueConversation = true }
}

// WithResume resumes a specific local session by ID, sent as
// --resume=<sessionID> (equals-joined). No client-side validation --
// malformed values are the CLI's problem to reject, matching the Python
// reference's flag-construction layer.
func WithResume(sessionID string) Option {
	return func(o *options) { o.resume = sessionID }
}

// WithSessionID pins the CLI-created session ID, sent as
// --session-id=<sessionID> (equals-joined).
func WithSessionID(sessionID string) Option {
	return func(o *options) { o.sessionID = sessionID }
}

// WithForkSession forks the resumed session instead of continuing it in
// place, adding --fork-session.
func WithForkSession() Option {
	return func(o *options) { o.forkSession = true }
}

// WithResumeSessionAt resumes a session at a specific transcript entry,
// sent as --resume-session-at=<entryUUID> (equals-joined).
func WithResumeSessionAt(entryUUID string) Option {
	return func(o *options) { o.resumeSessionAt = entryUUID }
}

// WithResumeDropsTurn drops a turn when resuming, sent as
// --resume-drops-turn=<turnUUID> (equals-joined). Pointer-backed so an
// explicitly-empty argument still emits --resume-drops-turn= -- Python's
// condition is "is not None", not truthiness.
func WithResumeDropsTurn(turnUUID string) Option {
	return func(o *options) { o.resumeDropsTurn = &turnUUID }
}

// withExtraEnv and withCloseGracePeriod are test-only knobs (unexported: no
// production caller needs to override the subprocess environment or the
// close grace period, but the fake-CLI test harness needs both).
func withExtraEnv(env []string) Option {
	return func(o *options) { o.extraEnv = env }
}

func withCloseGracePeriod(d time.Duration) Option {
	return func(o *options) { o.closeGracePeriod = d }
}

// Client drives one claude CLI subprocess rooted at a task's git worktree.
//
// A single read-loop goroutine (started in New) owns the CLI's stdout for
// the Client's lifetime: it resolves outbound control requests, dispatches
// inbound ones onto per-request handler goroutines, and forwards every other
// message onto the persistent stream exposed by ReceiveMessages.
type Client struct {
	tr               *transport
	permissionPolicy PermissionPolicy
	closeGracePeriod time.Duration
	controlTimeout   time.Duration

	msgs    chan Message
	closing chan struct{}

	// streamErr records why readLoop ended the message stream (nil for a
	// clean Close), read via Err after the stream channel closes.
	streamErr   error
	streamErrMu sync.RWMutex

	closeOnce sync.Once

	pending   map[string]*pendingEntry
	pendingMu sync.Mutex

	inflight   map[string]context.CancelFunc
	inflightMu sync.Mutex
	handlerWG  sync.WaitGroup

	hookMu        sync.Mutex
	hookCallbacks map[string]HookCallback

	// sdkMcpServers is populated once in New and never mutated afterward,
	// so reads from dispatch goroutines need no lock (SdkMcpServer's own
	// mutex guards its tool map).
	sdkMcpServers map[string]*SdkMcpServer

	// baseCtx is the Client-lifetime context that Close cancels so every
	// inbound control-request handler (each derived from it) stops before
	// teardown; it is never passed as a function parameter by design.
	baseCtx    context.Context //nolint:containedctx  // Client-lifetime base for handler contexts, cancelled by Close
	baseCancel context.CancelFunc
}

// New spawns `claude` with its working directory set to worktreePath, ready
// to receive prompts via Prompt.
//
// Defaults: permission mode "default" (the CLI's own default -- prompt for
// anything not obviously safe, rather than New silently widening it) paired
// with AutoDenyPolicy for the can_use_tool control requests that still
// arrive under it. No UI is wired up yet to make an informed allow/deny
// call, and a wrongly-approved tool use (e.g. an errant Bash command) is far
// more costly than a wrongly-denied one, which just surfaces to the caller
// as a denial the agent can react to. A caller that wants a fully
// autonomous run can opt in explicitly with
// WithPermissionMode("bypassPermissions") and/or
// WithPermissionPolicy(AutoApprovePolicy{}).
func New(worktreePath string, opts ...Option) (*Client, error) { //nolint:gocyclo,funlen  // sequential construction steps (options, binary resolution, spawn, initialize handshake), not nested branching
	o := options{
		permissionMode:   "default",
		permissionPolicy: AutoDenyPolicy{},
		closeGracePeriod: defaultCloseGracePeriod,
	}
	for _, opt := range opts {
		opt(&o)
	}

	sdkServers := make(map[string]*SdkMcpServer, len(o.sdkMcpServerList))
	for _, s := range o.sdkMcpServerList {
		if _, dup := sdkServers[s.name]; dup {
			return nil, fmt.Errorf("claudecode: duplicate SDK MCP server name %q", s.name)
		}

		sdkServers[s.name] = s
	}

	mcpConfig, err := resolveMCPConfig(&o)
	if err != nil {
		return nil, err
	}

	o.mcpConfig = mcpConfig

	settings, err := resolveSettings(&o)
	if err != nil {
		return nil, err
	}

	o.settings = settings

	args := buildArgs(&o)

	env := buildSubprocessEnv(&o)

	resolvedCLIPath, err := resolveCLIPath(o.cliPath)
	if err != nil {
		return nil, err
	}

	tr, err := startTransport(worktreePath, resolvedCLIPath, args, env, o.logWriter)
	if err != nil {
		return nil, err
	}

	// Advisory version probe: best-effort, never blocks or fails New --
	// bounded by its own 2s context even if the -v invocation hangs.
	go checkCLIVersion(resolvedCLIPath, env, o.logWriter)

	baseCtx, baseCancel := context.WithCancel(context.Background())

	c := &Client{
		tr:               tr,
		permissionPolicy: o.permissionPolicy,
		closeGracePeriod: o.closeGracePeriod,
		controlTimeout:   defaultControlTimeout,
		msgs:             make(chan Message, 100),
		closing:          make(chan struct{}),
		pending:          make(map[string]*pendingEntry),
		inflight:         make(map[string]context.CancelFunc),
		hookCallbacks:    make(map[string]HookCallback),
		sdkMcpServers:    sdkServers,
		baseCtx:          baseCtx,
		baseCancel:       baseCancel,
	}
	go c.readLoop()

	// The control channel must be initialized before the CLI accepts any
	// prompt; a failed handshake is a construction failure. Registered hook
	// callbacks are minted hook_<n> IDs here (single-threaded: the read
	// loop can't receive a hook_callback before initialize completes) and
	// only the IDs travel on the wire -- the callbacks stay Go-side, looked
	// up by ID when hook_callback requests arrive.
	var initExtra map[string]any
	if len(o.hooks) > 0 || len(o.agents) > 0 || skillsListActive(o.skills) {
		initExtra = map[string]any{}
	}

	if len(o.hooks) > 0 {
		hooksPayload := map[string][]map[string]any{}
		counter := 0

		for event, matchers := range o.hooks {
			for _, m := range matchers {
				var ids []string

				for _, cb := range m.Hooks {
					id := fmt.Sprintf("hook_%d", counter)
					counter++

					c.hookMu.Lock()
					c.hookCallbacks[id] = cb
					c.hookMu.Unlock()

					ids = append(ids, id)
				}

				entry := map[string]any{"matcher": m.Matcher, "hookCallbackIds": ids}
				if m.Timeout > 0 {
					entry["timeout"] = m.Timeout.Seconds()
				}

				hooksPayload[string(event)] = append(hooksPayload[string(event)], entry)
			}
		}

		initExtra["hooks"] = hooksPayload
	}

	if len(o.agents) > 0 {
		initExtra["agents"] = o.agents
	}

	if skillsListActive(o.skills) {
		initExtra["skills"] = o.skills.list
	}

	if _, err := c.sendControlRequest(context.Background(), "initialize", initExtra); err != nil {
		_ = c.Close()
		return nil, &CLIConnectionError{Err: fmt.Errorf("initialize: %w", err)}
	}

	return c, nil
}

// buildArgs constructs the CLI argv, mirroring the Python SDK's
// _build_command: the always-present stream-json flags and permission mode,
// then each optionally-configured flag in the reference's order. Options
// left unset produce no flag at all.
func buildArgs(o *options) []string { //nolint:gocyclo,funlen  // flat one-flag-per-branch mapping, mirrors the Python reference's order
	args := []string{
		"--output-format", "stream-json",
		"--verbose",
	}

	if sp := o.systemPrompt; sp == nil {
		args = append(args, "--system-prompt", "")
	} else {
		switch sp.kind {
		case systemPromptPlain:
			args = append(args, "--system-prompt", sp.value)
		case systemPromptFile:
			args = append(args, "--system-prompt-file", sp.value)
		case systemPromptPresetAppend:
			args = append(args, "--append-system-prompt", sp.append)
		}
	}

	if t := o.tools; t != nil {
		switch t.kind {
		case toolsPreset:
			args = append(args, "--tools", "default")
		case toolsList:
			args = append(args, "--tools", strings.Join(t.list, ","))
		}
	}

	allowed := effectiveAllowedTools(o)
	if len(allowed) > 0 {
		args = append(args, "--allowedTools", strings.Join(allowed, ","))
	}

	if o.maxTurns > 0 {
		args = append(args, "--max-turns", strconv.Itoa(o.maxTurns))
	}

	if o.maxBudgetUSD != nil {
		args = append(args, "--max-budget-usd", strconv.FormatFloat(*o.maxBudgetUSD, 'f', -1, 64))
	}

	if len(o.disallowedTools) > 0 {
		args = append(args, "--disallowedTools", strings.Join(o.disallowedTools, ","))
	}

	if o.taskBudget != nil {
		args = append(args, "--task-budget", strconv.Itoa(*o.taskBudget))
	}

	if o.model != "" {
		args = append(args, "--model", o.model)
	}

	if o.fallbackModel != "" {
		args = append(args, "--fallback-model", o.fallbackModel)
	}

	if len(o.betas) > 0 {
		args = append(args, "--betas", strings.Join(o.betas, ","))
	}

	if o.permissionPromptTool != "" {
		args = append(args, "--permission-prompt-tool", o.permissionPromptTool)
	}

	args = append(args, "--permission-mode", o.permissionMode)

	if o.settings != "" {
		args = append(args, "--settings", o.settings)
	}

	for _, dir := range o.addDirs {
		args = append(args, "--add-dir", dir)
	}

	if o.mcpConfig != "" {
		args = append(args, "--mcp-config", o.mcpConfig)
	}

	if o.includePartial {
		args = append(args, "--include-partial-messages")
	}

	if o.includeHookEvents {
		args = append(args, "--include-hook-events")
	}

	if o.strictMcpConfig {
		args = append(args, "--strict-mcp-config")
	}

	sources := o.settingSources
	if !o.settingSourcesSet && skillsActive(o.skills) {
		// Python's _apply_skills_defaults: skills need user/project
		// settings loaded, so default --setting-sources only when the
		// caller didn't choose sources themselves.
		sources = []string{"user", "project"}
	}

	if o.settingSourcesSet || sources != nil {
		// Equals form so a source name can never be parsed as a separate
		// flag, mirroring the Python SDK's guard. Emitted whenever
		// WithSettingSources was called -- an explicit zero-arg call
		// sends --setting-sources= -- or when skills defaulted it; never
		// otherwise.
		args = append(args, "--setting-sources="+strings.Join(sources, ","))
	}

	for _, dir := range o.pluginDirs {
		args = append(args, "--plugin-dir", dir)
	}

	for flag, value := range o.extraArgs {
		switch {
		case value == nil:
			args = append(args, "--"+flag)
		case strings.HasPrefix(*value, "-"):
			args = append(args, "--"+flag+"="+*value)
		default:
			args = append(args, "--"+flag, *value)
		}
	}

	if t := o.thinking; t != nil {
		switch t.kind {
		case thinkingAdaptive:
			args = append(args, "--thinking", "adaptive")
		case thinkingEnabled:
			args = append(args, "--max-thinking-tokens", strconv.Itoa(t.budgetTokens))
		case thinkingDisabled:
			args = append(args, "--thinking", "disabled")
		}

		if t.kind != thinkingDisabled && t.display != "" {
			args = append(args, "--thinking-display", t.display)
		}
	} else if o.maxThinkingTokens != nil {
		args = append(args, "--max-thinking-tokens", strconv.Itoa(*o.maxThinkingTokens))
	}

	if o.effort != "" {
		args = append(args, "--effort", o.effort)
	}

	if o.jsonSchema != "" {
		args = append(args, "--json-schema", o.jsonSchema)
	}

	if o.continueConversation {
		args = append(args, "--continue")
	}

	if o.resume != "" {
		args = append(args, "--resume="+o.resume)
	}

	if o.sessionID != "" {
		args = append(args, "--session-id="+o.sessionID)
	}

	if o.forkSession {
		args = append(args, "--fork-session")
	}

	if o.resumeSessionAt != "" {
		args = append(args, "--resume-session-at="+o.resumeSessionAt)
	}

	if o.resumeDropsTurn != nil {
		args = append(args, "--resume-drops-turn="+*o.resumeDropsTurn)
	}

	args = append(args, "--input-format", "stream-json")

	return args
}

// skillsActive reports whether any skills option was set to a meaningful
// value (the all-sentinel, or a non-empty list) and therefore the
// auto-configuration side effects apply.
func skillsActive(sk *skillsConfig) bool {
	return sk != nil && (sk.all || len(sk.list) > 0)
}

// skillsListActive reports whether the explicit-list form carries at
// least one skill and so initialize's "skills" key must be sent (the
// all-sentinel never sends it).
func skillsListActive(sk *skillsConfig) bool {
	return sk != nil && len(sk.list) > 0
}

// effectiveAllowedTools unions the caller's allowed tools with the
// skill-derived entries ("Skill" for all-skills, "Skill(<name>)" per named
// skill), without duplicating entries the caller already listed.
func effectiveAllowedTools(o *options) []string {
	allowed := o.allowedTools
	if !skillsActive(o.skills) {
		return allowed
	}

	var derived []string
	if o.skills.all {
		derived = []string{"Skill"}
	} else {
		for _, name := range o.skills.list {
			derived = append(derived, "Skill("+name+")")
		}
	}

	for _, d := range derived {
		if !slices.Contains(allowed, d) {
			allowed = append(allowed, d)
		}
	}

	return allowed
}

// buildSubprocessEnv preserves the test-only wholesale environment override
// and the legacy pure-inheritance path (no WithEnv and no WithClientApp:
// the subprocess inherits the process environment unchanged, including the
// quirk that WithEnableFileCheckpointing alone sets no variable). SDK
// options otherwise layer onto inheritance via buildEnv.
func buildSubprocessEnv(o *options) []string {
	if o.env == nil && (o.extraEnv != nil || o.clientApp == nil) {
		return o.extraEnv
	}

	caller := make([]string, 0, len(o.env)+2)
	if o.enableFileCheckpointing && !hasEnvKey(o.env, "CLAUDE_CODE_ENABLE_SDK_FILE_CHECKPOINTING") {
		caller = append(caller, "CLAUDE_CODE_ENABLE_SDK_FILE_CHECKPOINTING=true")
	}
	caller = append(caller, o.env...)
	if o.clientApp != nil {
		caller = append(caller, "CLAUDE_AGENT_SDK_CLIENT_APP="+*o.clientApp)
	}

	return buildEnv(caller)
}

func hasEnvKey(env []string, key string) bool {
	for _, kv := range env {
		if strings.HasPrefix(kv, key+"=") {
			return true
		}
	}

	return false
}

// resolveSettings computes the final --settings value: without sandbox
// settings it is o.settings passed through unchanged; otherwise the
// marshaled SandboxSettings is added as a "sandbox" key -- merged into an
// inline-JSON WithSettings value (overwriting any existing "sandbox" key)
// or emitted alone. A non-JSON WithSettings value cannot be merged into,
// so that combination is an error.
func resolveSettings(o *options) (string, error) {
	if o.sandbox == nil {
		return o.settings, nil
	}

	sandboxJSON, err := json.Marshal(*o.sandbox)
	if err != nil {
		return "", fmt.Errorf("claudecode: marshal sandbox settings: %w", err)
	}

	merged := map[string]json.RawMessage{}
	if o.settings != "" {
		if err := json.Unmarshal([]byte(o.settings), &merged); err != nil {
			return "", fmt.Errorf("claudecode: WithSettings value must be an inline JSON object and cannot be merged with WithSandbox: %w", err)
		}
		if merged == nil {
			return "", fmt.Errorf("claudecode: WithSettings value must be an inline JSON object and cannot be merged with WithSandbox")
		}
	}

	merged["sandbox"] = sandboxJSON

	out, err := json.Marshal(merged)
	if err != nil {
		return "", fmt.Errorf("claudecode: marshal merged settings: %w", err)
	}

	return string(out), nil
}

// QueryOnce runs a single prompt through a fresh Client: New, Prompt,
// Close (deferred, so it runs whether Prompt succeeded or errored). Pure
// sugar over the three calls -- Python's module-level query().
func QueryOnce(ctx context.Context, worktreePath, text string, updates chan<- Message, opts ...Option) (ResultMessage, error) {
	c, err := New(worktreePath, opts...)
	if err != nil {
		// Prompt's "updates is always closed" guarantee must hold for
		// QueryOnce's own return paths too -- a consumer ranging over
		// updates must see it close even when New failed and Prompt never
		// ran.
		close(updates)
		return ResultMessage{}, err
	}
	defer func() { _ = c.Close() }()

	return c.Prompt(ctx, text, updates)
}

type wireUserTurn struct {
	IsSynthetic bool            `json:"isSynthetic,omitempty"`
	Type        string          `json:"type"`
	SessionID   string          `json:"session_id,omitempty"`
	Message     wireUserContent `json:"message"`
}

// wireUserContent is the message of a user turn. Content is a string for a
// plain-text turn and a []PromptBlock for a multi-block one; the CLI accepts
// both on its stream-json input.
type wireUserContent struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

// Prompt sends text as a new user turn and streams the CLI's response onto
// updates as each message arrives -- forwarded incrementally, not buffered
// until the turn ends -- returning once the terminal "result" message is
// received. updates is always closed before Prompt returns, including on
// error. can_use_tool control requests are handled internally via the
// client's PermissionPolicy and never appear on updates.
//
// Prompt is now a convenience wrapper over the persistent engine: it sends
// the turn with Query and forwards from ReceiveResponse until the turn's
// ResultMessage.
func (c *Client) Prompt(ctx context.Context, text string, updates chan<- Message) (ResultMessage, error) {
	defer close(updates)

	if err := c.Query(ctx, text); err != nil {
		return ResultMessage{}, err
	}

	return c.forwardTurn(ctx, updates)
}

// PromptBlocks is Prompt for a multi-block user turn (text and images): it
// sends blocks with QueryBlocks and streams the response onto updates exactly
// as Prompt does, including closing updates before it returns.
func (c *Client) PromptBlocks(ctx context.Context, blocks []PromptBlock, updates chan<- Message) (ResultMessage, error) {
	defer close(updates)

	if err := c.QueryBlocks(ctx, blocks); err != nil {
		return ResultMessage{}, err
	}

	return c.forwardTurn(ctx, updates)
}

// forwardTurn forwards the in-flight turn's messages onto updates until its
// ResultMessage, which it returns instead of forwarding.
//
// It does not stop at a result the CLI produced for a background-task
// notification. Resuming a session whose previous process left a background
// shell command behind (started with run_in_background) makes the CLI report
// that command as lost with a task_notification and answer it with its own
// empty, zero-turn result BEFORE it handles the turn just sent; the turn's real
// reply is the next result on the same stream (observed with claude 2.1.303).
// Each task_notification allows one such empty result to be skipped, so a turn
// whose genuine result is empty (a local slash command with no output) still
// ends at its own result.
func (c *Client) forwardTurn(ctx context.Context, updates chan<- Message) (ResultMessage, error) {
	notifications := 0

	for {
		sawResult := false

		for msg := range c.ReceiveResponse(ctx) {
			switch m := msg.(type) {
			case TaskNotificationMessage:
				notifications++
			case ResultMessage:
				sawResult = true

				if notifications > 0 && isNotificationResult(m) {
					notifications--

					continue
				}

				return m, nil
			}

			select {
			case updates <- msg:
			case <-ctx.Done():
				return ResultMessage{}, ctx.Err()
			}
		}

		if err := ctx.Err(); err != nil {
			return ResultMessage{}, err
		}

		if !sawResult {
			return ResultMessage{}, errors.New("claudecode: cli exited before sending a result message")
		}
		// A skipped result ended this read; the turn's own messages follow.
	}
}

// isNotificationResult reports whether res is the empty result the CLI emits
// for a turn it started by itself to handle a background-task notification:
// no turns, no stop reason, no output, not an error. A real turn has at least
// one turn and a stop reason. ModelUsage is deliberately not checked: on a
// resumed session it repeats the previous turn's usage.
func isNotificationResult(res ResultMessage) bool {
	return res.NumTurns == 0 && res.StopReason == "" && !res.IsError && res.Result == ""
}

// PID is the operating-system process id of the Claude Code CLI subprocess this
// client started, valid from the moment New returns (the process is started
// there). It lets a host that spawned the client bind something to that process
// tree (a per-run socket whose peer check admits only the CLI and its
// descendants, for example). It returns 0 for a nil client or one with no
// process.
//
// The id is the process New started. If the configured CLI is a wrapper that
// execs the real binary the pid is the real CLI's; if the wrapper forks the real
// CLI as a child the pid is the wrapper's, and the real CLI is its descendant
// only while the wrapper lives. The CLI does not get its own process group (the
// pid is not a group id): do not signal -pid. The number is valid only while the
// process has not exited: after ANY exit (a crash as much as Close) the process
// has been reaped and the number may be reused by the operating system, and
// PID() keeps returning it. A host that trusts the pid should record the
// process's start time when it binds, and compare it again on every use.
func (c *Client) PID() int {
	if c == nil || c.tr == nil || c.tr.cmd == nil || c.tr.cmd.Process == nil {
		return 0
	}

	return c.tr.cmd.Process.Pid
}

// Close cancels the read loop and any in-flight inbound control-request
// handlers, force-fails pending outbound control requests, then tears down
// the CLI subprocess via the existing stdin-close -> grace period ->
// force-kill sequence. Safe to call more than once.
func (c *Client) Close() error {
	var closeErr error

	c.closeOnce.Do(func() {
		close(c.closing)
		// Cancels the base context every inbound handler derives from, so
		// even handlers registered after the inflight snapshot are stopped
		// before the wait below.
		c.baseCancel()
		c.cancelAllInflightHandlers()
		c.failAllPending(errors.New("claudecode: client closed"))
		c.handlerWG.Wait()
		closeErr = c.tr.close(c.closeGracePeriod)
	})

	return closeErr
}
