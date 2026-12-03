import { type KeyboardEvent, useId, useRef, useState } from 'react';

import { field } from '@/ui';

interface Props {
    id: string;
    value: string;
    hosts: string[];
    onChange: (value: string) => void;
}

// HostCombobox is a server address field that suggests the configured hosts in a list opening below it.
export default function HostCombobox({ id, value, hosts, onChange }: Props) {
    const listId = useId();
    const list = useRef<HTMLUListElement>(null);
    const [open, setOpen] = useState(false);
    // The list is unfiltered until the user types, so reopening it on a chosen host still shows every host.
    const [typed, setTyped] = useState(false);
    const [active, setActive] = useState(-1);

    const shown = typed ? hosts.filter((h) => h.toLowerCase().includes(value.toLowerCase())) : hosts;

    function show() {
        setOpen(true);
        setTyped(false);
        setActive(hosts.indexOf(value));
    }

    function pick(host: string) {
        onChange(host);
        setOpen(false);
    }

    function move(to: number) {
        setActive(to);
        list.current?.children[to]?.scrollIntoView({ block: 'nearest' });
    }

    function onKeyDown(e: KeyboardEvent<HTMLInputElement>) {
        if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
            e.preventDefault();
            if (!open) return show();
            const step = e.key === 'ArrowDown' ? 1 : -1;
            move(Math.min(Math.max(active + step, 0), shown.length - 1));
        } else if (e.key === 'Enter' && open && shown[active]) {
            e.preventDefault();
            pick(shown[active]);
        } else if (e.key === 'Escape' && open) {
            e.preventDefault();
            setOpen(false);
        }
    }

    return (
        <div className="relative flex min-w-0 max-w-md flex-1">
            <input
                id={id}
                role="combobox"
                aria-expanded={open}
                aria-controls={listId}
                aria-autocomplete="list"
                aria-activedescendant={open && shown[active] ? `${listId}-${active}` : undefined}
                value={value}
                onChange={(e) => {
                    onChange(e.target.value);
                    setOpen(true);
                    setTyped(true);
                    setActive(0);
                }}
                onClick={() => (open ? setOpen(false) : show())}
                onKeyDown={onKeyDown}
                onBlur={() => setOpen(false)}
                placeholder="host:port"
                autoComplete="off"
                spellCheck={false}
                required
                className={`${field} h-8 min-w-0 flex-1 pr-8 font-mono text-[13px]`}
            />
            <svg
                aria-hidden
                viewBox="0 0 16 16"
                className="pointer-events-none absolute top-1/2 right-2.5 size-3.5 -translate-y-1/2 text-zinc-400"
            >
                <path
                    d="m4 6 4 4 4-4"
                    fill="none"
                    stroke="currentColor"
                    strokeWidth="1.5"
                    strokeLinecap="round"
                    strokeLinejoin="round"
                />
            </svg>
            {open && shown.length > 0 && (
                <ul
                    ref={list}
                    id={listId}
                    role="listbox"
                    className="absolute top-full right-0 left-0 z-20 mt-1 max-h-80 overflow-y-auto rounded-md border border-zinc-200 bg-white py-1 font-mono text-[13px] shadow-lg"
                >
                    {shown.map((h, i) => (
                        <li
                            key={h}
                            id={`${listId}-${i}`}
                            role="option"
                            aria-selected={h === value}
                            // Keeps focus in the input so its blur doesn't close the list before the click lands.
                            onMouseDown={(e) => e.preventDefault()}
                            onClick={() => pick(h)}
                            onMouseMove={() => setActive(i)}
                            className={`cursor-default truncate px-2.5 py-1.5 aria-selected:font-medium ${i === active ? 'bg-zinc-100 text-zinc-900' : 'text-zinc-700'}`}
                        >
                            {h}
                        </li>
                    ))}
                </ul>
            )}
        </div>
    );
}
