// The console imports exactly this module (manifest `ui.entry`, served at
// /api/v1/plugins/<id>/ui/index.js). A slot names its component in the
// manifest — `ui.slots` maps a slot id to an exported name, so
// "HelloAgentPanel" is what fills the `agent.panel` slot — and since manifest
// API 1.1 a page names its component too, through `ui.pages[].component`, which
// is how "HelloPage" fills the page "/". React and the SDK stay external; this
// file must export components only, nothing with side effects.
export { HelloPage } from "./HelloPage";
export { HelloAgentPanel } from "./HelloAgentPanel";
export type { HelloAgentPanelProps } from "./HelloAgentPanel";
