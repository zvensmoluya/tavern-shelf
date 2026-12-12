import { isolateHistory } from "@codemirror/commands";
import { Decoration, keymap, MatchDecorator, ViewPlugin, type EditorView, type ViewUpdate } from "@codemirror/view";

export const cardPlaceholders = [
  { text: "{{user}}", key: "1", label: "用户" },
  { text: "{{char}}", key: "2", label: "角色" },
] as const;

export function insertPlaceholder(view: EditorView | undefined, text: string) {
  if (!view || view.state.readOnly || view.composing) return false;
  view.dispatch({
    ...view.state.replaceSelection(text),
    annotations: isolateHistory.of("full"),
    userEvent: "input",
    scrollIntoView: true,
  });
  view.focus();
  return true;
}

const matches = new MatchDecorator({
  regexp: /\{\{(?:user|char)\}\}/g,
  decoration: Decoration.mark({ class: "cm-card-placeholder" }),
});

export const placeholderExtensions = [
  keymap.of(cardPlaceholders.map(({ text, key }) => ({
    key: "Alt-" + key,
    run: view => insertPlaceholder(view, text),
  }))),
  ViewPlugin.define(view => ({
    decorations: matches.createDeco(view),
    update(change: ViewUpdate) {
      this.decorations = matches.updateDeco(change, this.decorations);
    },
  }), { decorations: plugin => plugin.decorations }),
];
