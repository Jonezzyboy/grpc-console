import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands';
import { json, jsonParseLinter } from '@codemirror/lang-json';
import {
    bracketMatching,
    foldGutter,
    foldKeymap,
    HighlightStyle,
    indentOnInput,
    syntaxHighlighting,
} from '@codemirror/language';
import { linter, lintGutter } from '@codemirror/lint';
import { EditorState, Prec, Transaction } from '@codemirror/state';
import { EditorView, keymap, lineNumbers } from '@codemirror/view';
import { tags as t } from '@lezer/highlight';
import { useEffect, useRef } from 'react';

interface Props {
    label: string;
    value: string;
    onChange?: (value: string) => void;
    onSubmit?: () => void;
    readOnly?: boolean;
    className?: string;
}

const highlight = HighlightStyle.define([
    { tag: t.propertyName, color: '#18181b' },
    { tag: t.string, color: '#047857' },
    { tag: t.number, color: '#b45309' },
    { tag: [t.bool, t.null], color: '#7c3aed' },
    { tag: [t.separator, t.squareBracket, t.brace], color: '#a1a1aa' },
]);

const theme = EditorView.theme({
    '&': { height: '100%', fontSize: '13px', backgroundColor: 'transparent' },
    '&.cm-focused': { outline: 'none' },
    '.cm-scroller': { fontFamily: 'var(--font-mono)', lineHeight: '1.65' },
    '.cm-content': { padding: '0 0 16px' },
    '.cm-gutters': { backgroundColor: 'transparent', border: 'none', color: '#d4d4d8' },
    '.cm-lineNumbers .cm-gutterElement': { padding: '0 8px 0 16px' },
    '.cm-foldGutter .cm-gutterElement': { color: '#a1a1aa', cursor: 'pointer' },
    '.cm-matchingBracket': { backgroundColor: '#e4e4e7', outline: 'none' },
    '.cm-foldPlaceholder': { backgroundColor: '#f4f4f5', border: 'none', color: '#71717a', padding: '0 4px' },
    '.cm-lintRange-error': { backgroundImage: 'none', textDecoration: 'underline wavy #dc2626' },
});

// JsonEditor is a CodeMirror JSON editor, or a highlighted read-only viewer with readOnly.
export default function JsonEditor({ label, value, onChange, onSubmit, readOnly = false, className }: Props) {
    const host = useRef<HTMLDivElement>(null);
    const view = useRef<EditorView>(null);
    const latest = useRef({ value, onChange, onSubmit });

    useEffect(() => {
        latest.current = { value, onChange, onSubmit };
    });

    useEffect(() => {
        const editing = readOnly
            ? [EditorState.readOnly.of(true), EditorView.editable.of(false)]
            : [
                  history(),
                  indentOnInput(),
                  linter(jsonParseLinter(), { delay: 300 }),
                  lintGutter(),
                  Prec.highest(
                      keymap.of([
                          {
                              key: 'Mod-Enter',
                              run: () => {
                                  latest.current.onSubmit?.();
                                  return true;
                              },
                          },
                      ]),
                  ),
                  keymap.of([...defaultKeymap, ...historyKeymap, indentWithTab]),
              ];

        const editor = new EditorView({
            parent: host.current!,
            state: EditorState.create({
                doc: latest.current.value,
                extensions: [
                    lineNumbers(),
                    foldGutter(),
                    bracketMatching(),
                    json(),
                    syntaxHighlighting(highlight),
                    keymap.of(foldKeymap),
                    theme,
                    EditorView.contentAttributes.of({ 'aria-label': label }),
                    EditorView.updateListener.of((u) => {
                        if (u.docChanged) {
                            latest.current.onChange?.(u.state.doc.toString());
                        }
                    }),
                    ...editing,
                ],
            }),
        });
        view.current = editor;

        return () => editor.destroy();
    }, [label, readOnly]);

    useEffect(() => {
        const editor = view.current;
        if (editor && editor.state.doc.toString() !== value) {
            // Replacing the document, such as on picking another method, shouldn't be undoable...
            editor.dispatch({
                changes: { from: 0, to: editor.state.doc.length, insert: value },
                annotations: Transaction.addToHistory.of(false),
            });
        }
    }, [value]);

    return <div ref={host} className={className} />;
}
