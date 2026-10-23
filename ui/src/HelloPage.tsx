import { useHello } from "./useHello";

// HelloPage is the manifest's page "/" ("Hello"). It shows the greeting of
// one backend call, in plain markup and plain text: no console primitives and
// no SDK are used, because how the console shares them with plugin bundles is
// not defined yet (open issue, label `blocked-on-ainsel`). What the design also
// promises — the current user and their groups — needs the SDK context, which
// is an open contract, so this template leaves it out.
export function HelloPage() {
  const state = useHello();

  if (state.status === "loading") return <p>Loading...</p>;
  if (state.status === "error") return <p>Could not reach hello-world</p>;

  return (
    <section>
      <h1>Hello World</h1>
      <p>{state.data.message}</p>
      <p>hello-world {state.data.version}</p>
    </section>
  );
}
