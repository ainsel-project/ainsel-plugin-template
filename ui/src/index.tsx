// The console imports exactly this module (manifest `ui.entry`, served at
// /ui/index.js). A slot names its component in the manifest — `ui.slots` maps a
// slot id to an exported name, so "HelloAgentPanel" is what fills the
// `agent.panel` slot. Which component a page entry gets is not a defined
// contract yet (issue #3), so HelloPage is simply exported under its own name
// and nothing here depends on that lookup. React and the SDK stay external;
// this file must export components only, nothing with side effects.
export { HelloPage } from "./HelloPage";
export { HelloAgentPanel } from "./HelloAgentPanel";
export type { HelloAgentPanelProps } from "./HelloAgentPanel";
