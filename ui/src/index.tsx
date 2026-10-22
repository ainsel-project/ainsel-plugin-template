// The console imports exactly this module (manifest `ui.entry`, served at
// /ui/index.js) and looks up the exported components by the names the
// manifest lists — the page component for a page path and, here,
// "HelloAgentPanel" for the `agent.panel` slot. React and the SDK stay
// external; this file must export components only, nothing with side effects.
export { HelloPage } from "./HelloPage";
export { HelloAgentPanel } from "./HelloAgentPanel";
export type { HelloAgentPanelProps } from "./HelloAgentPanel";
