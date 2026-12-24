import { Component, type ReactNode } from "react";
import { Button } from "./ui";

/** Shows a message instead of an empty window if the UI hits a bug. */
export class ErrorScreen extends Component<{ children: ReactNode }, { failed: boolean }> {
  state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  render() {
    if (!this.state.failed) return this.props.children;
    return (
      <main role="alert" className="mx-auto flex h-full max-w-md flex-col items-start justify-center gap-4">
        <h1 className="font-display text-2xl font-semibold">Something went wrong in the window</h1>
        <p className="text-quiet">Your files are not affected. Reload the window to carry on. If this keeps happening, restart the app.</p>
        <Button look="primary" onClick={() => location.reload()}>Reload</Button>
      </main>
    );
  }
}
