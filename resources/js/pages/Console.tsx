import { Head, Link } from '@inertiajs/react';
import { type SubmitEvent, useRef, useState } from 'react';

import JsonEditor from '@/components/JsonEditor';
import { field, ghostButton, primaryButton } from '@/ui';

interface Method {
    path: string;
    streaming: boolean;
    template: unknown;
    example: unknown;
}

interface Catalog {
    source: 'reflection' | 'protos';
    services: Service[] | null;
    skipped: string[] | null;
}

interface Service {
    name: string;
    methods: Method[];
}

type Result = { ok: true; body: string; ms: number } | { ok: false; code: string; message: string; ms?: number };

// fetch doesn't send the CSRF cookie back as a header the way Inertia's client does...
function xsrfToken() {
    const cookie = document.cookie.split('; ').find((c) => c.startsWith('XSRF-TOKEN='));

    return cookie ? decodeURIComponent(cookie.slice('XSRF-TOKEN='.length)) : '';
}

function parseHeaders(text: string) {
    const headers: Record<string, string> = {};
    for (const line of text.split('\n')) {
        const at = line.indexOf(':');
        if (at > 0) {
            headers[line.slice(0, at).trim().toLowerCase()] = line.slice(at + 1).trim();
        }
    }

    return headers;
}

async function post(url: string, data: unknown) {
    const res = await fetch(url, {
        method: 'POST',
        body: JSON.stringify(data),
        headers: { Accept: 'application/json', 'Content-Type': 'application/json', 'X-XSRF-TOKEN': xsrfToken() },
    });
    if (res.status === 401 || res.status === 419) {
        window.location.assign('/login');
    }
    const body = await res.json();
    if (!res.ok) {
        throw new Error(body.error ?? body.message ?? res.statusText);
    }

    return body;
}

// Splits "rpc error: code = NotFound desc = …" into its status code and message.
function rpcError(message: string) {
    const m = /code = (\w+) desc = ([\s\S]*)/.exec(message);

    return m ? { code: m[1], message: m[2] } : { code: 'Error', message };
}

function splitName(name: string) {
    const at = name.lastIndexOf('.');

    return { pkg: name.slice(0, at + 1), short: name.slice(at + 1) };
}

const OTHER = '';
const isMac = typeof navigator !== 'undefined' && /Mac|iPhone|iPad/.test(navigator.userAgent);

export default function Console({ hosts }: { hosts: string[] | null }) {
    const known = hosts ?? [];
    const [target, setTarget] = useState(known[0] ?? 'localhost:50051');
    const [custom, setCustom] = useState(known.length === 0);
    const [tls, setTls] = useState(false);
    const [headers, setHeaders] = useState('');
    const [showHeaders, setShowHeaders] = useState(false);
    const [catalog, setCatalog] = useState<Catalog>();
    const [connectError, setConnectError] = useState('');
    const [method, setMethod] = useState<Method>();
    const [request, setRequest] = useState('{}');
    const [result, setResult] = useState<Result>();
    const [busy, setBusy] = useState<'connect' | 'send'>();
    const sendForm = useRef<HTMLFormElement>(null);

    const services = catalog?.services ?? [];
    const headerCount = Object.keys(parseHeaders(headers)).length;

    async function connect(e: SubmitEvent) {
        e.preventDefault();
        setBusy('connect');
        setConnectError('');
        try {
            setCatalog(await post('/grpc/reflections', { target, tls, headers: parseHeaders(headers) }));
            setMethod(undefined);
            setResult(undefined);
        } catch (err) {
            setConnectError((err as Error).message);
        } finally {
            setBusy(undefined);
        }
    }

    function choose(m: Method) {
        setMethod(m);
        setRequest(JSON.stringify(m.template, null, 2));
        setResult(undefined);
    }

    async function send(e: SubmitEvent) {
        e.preventDefault();
        if (!method || busy) return;

        try {
            JSON.parse(request);
        } catch (err) {
            setResult({ ok: false, code: 'Invalid JSON', message: (err as Error).message });
            return;
        }

        setBusy('send');
        const started = performance.now();
        try {
            const body = await post('/grpc/calls', {
                target,
                tls,
                headers: parseHeaders(headers),
                method: method.path,
                request,
            });
            setResult({ ok: true, body: JSON.stringify(body.response, null, 2), ms: performance.now() - started });
        } catch (err) {
            setResult({ ok: false, ...rpcError((err as Error).message), ms: performance.now() - started });
        } finally {
            setBusy(undefined);
        }
    }

    return (
        <>
            <Head title="gRPC console" />
            <div className="flex h-screen flex-col bg-white text-sm text-zinc-900">
                <header className="border-b border-zinc-200">
                    <form onSubmit={connect} className="flex items-center gap-2 px-4 py-2.5">
                        <span className="mr-3 font-semibold tracking-tight">gRPC console</span>
                        <label htmlFor="target" className="sr-only">
                            Server
                        </label>
                        {known.length > 0 && (
                            <div className="relative flex min-w-0 max-w-md flex-1">
                                <select
                                    id="target"
                                    value={custom ? OTHER : target}
                                    onChange={(e) => {
                                        setCustom(e.target.value === OTHER);
                                        setTarget(e.target.value);
                                    }}
                                    className={`${field} h-8 min-w-0 flex-1 appearance-none pr-8 font-mono text-[13px]`}
                                >
                                    {known.map((h) => (
                                        <option key={h} value={h}>
                                            {h}
                                        </option>
                                    ))}
                                    <option value={OTHER}>Other…</option>
                                </select>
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
                            </div>
                        )}
                        {custom && (
                            <input
                                id={known.length > 0 ? 'target-address' : 'target'}
                                aria-label={known.length > 0 ? 'Server address' : undefined}
                                value={target}
                                onChange={(e) => setTarget(e.target.value)}
                                placeholder="host:port"
                                className={`${field} h-8 min-w-0 max-w-md flex-1 font-mono text-[13px]`}
                                autoFocus={known.length > 0}
                                required
                            />
                        )}
                        <label className={`${ghostButton} h-8 cursor-pointer`}>
                            <input
                                type="checkbox"
                                checked={tls}
                                onChange={(e) => setTls(e.target.checked)}
                                className="accent-zinc-900"
                            />
                            TLS
                        </label>
                        <button
                            type="button"
                            onClick={() => setShowHeaders((s) => !s)}
                            aria-expanded={showHeaders}
                            aria-controls="headers"
                            className={`${ghostButton} h-8 aria-expanded:bg-zinc-100 aria-expanded:text-zinc-900`}
                        >
                            Headers
                            {headerCount > 0 && (
                                <span className="rounded-full bg-zinc-900 px-1.5 text-[11px] leading-4 font-medium text-white tabular-nums">
                                    {headerCount}
                                </span>
                            )}
                        </button>
                        <button type="submit" disabled={busy === 'connect'} className={`${primaryButton} h-8 min-w-24`}>
                            {busy === 'connect' ? 'Connecting…' : 'Connect'}
                        </button>
                        <Link href="/logout" method="post" as="button" className={`${ghostButton} h-8 ml-auto`}>
                            Log out
                        </Link>
                    </form>
                    {showHeaders && (
                        <div className="px-4 pb-3">
                            <label htmlFor="headers" className="sr-only">
                                Headers
                            </label>
                            <textarea
                                id="headers"
                                value={headers}
                                onChange={(e) => setHeaders(e.target.value)}
                                placeholder="authorization: Bearer …"
                                rows={3}
                                spellCheck={false}
                                autoFocus
                                className={`${field} w-full resize-y font-mono text-[13px]`}
                            />
                            <p className="mt-1 text-xs text-zinc-500">
                                One per line as <code className="font-mono">key: value</code>, sent with every request.
                            </p>
                        </div>
                    )}
                    {connectError && (
                        <p role="alert" className="border-t border-red-100 bg-red-50 px-4 py-2 text-red-700">
                            {connectError}
                        </p>
                    )}
                </header>

                <div className="flex min-h-0 flex-1">
                    <nav
                        aria-label="Services"
                        className="w-64 shrink-0 overflow-y-auto border-r border-zinc-200 bg-zinc-50/60 p-2"
                    >
                        {catalog && services.length === 0 && (
                            <p className="p-2 text-zinc-500">
                                {catalog.source === 'protos'
                                    ? "None of your local .proto files describe this server's services."
                                    : 'No services found.'}
                            </p>
                        )}
                        {services.map((s) => {
                            const { pkg, short } = splitName(s.name);

                            return (
                                <section key={s.name} className="mb-3">
                                    <h2 className="truncate px-2 py-1.5 text-xs font-medium" title={s.name}>
                                        <span className="text-zinc-400">{pkg}</span>
                                        <span className="text-zinc-700">{short}</span>
                                    </h2>
                                    <ul>
                                        {s.methods.map((m) => (
                                            <li key={m.path}>
                                                <button
                                                    type="button"
                                                    onClick={() => choose(m)}
                                                    disabled={m.streaming}
                                                    title={
                                                        m.streaming
                                                            ? 'Streaming methods are not supported yet'
                                                            : undefined
                                                    }
                                                    aria-current={method?.path === m.path}
                                                    className="flex w-full items-center gap-2 rounded-md px-2 py-1 text-left font-mono text-[13px] text-zinc-600 hover:bg-zinc-100 hover:text-zinc-900 focus-visible:outline-2 focus-visible:outline-zinc-900 disabled:text-zinc-400 disabled:hover:bg-transparent aria-[current=true]:bg-zinc-900/[0.07] aria-[current=true]:font-medium aria-[current=true]:text-zinc-900"
                                                >
                                                    <span className="truncate">{m.path.split('/')[1]}</span>
                                                    {m.streaming && (
                                                        <span className="ml-auto rounded border border-zinc-200 px-1 font-sans text-[10px] text-zinc-400 uppercase">
                                                            stream
                                                        </span>
                                                    )}
                                                </button>
                                            </li>
                                        ))}
                                    </ul>
                                </section>
                            );
                        })}
                        {!!catalog?.skipped?.length && (
                            <details className="px-2 text-xs text-zinc-500">
                                <summary className="cursor-pointer py-1.5">
                                    {catalog.skipped.length} proto files skipped
                                </summary>
                                <ul className="flex flex-col gap-1 font-mono break-all">
                                    {catalog.skipped.map((e) => (
                                        <li key={e}>{e}</li>
                                    ))}
                                </ul>
                            </details>
                        )}
                    </nav>

                    <main className="flex min-h-0 min-w-0 flex-1 flex-col">
                        {method ? (
                            <form ref={sendForm} onSubmit={send} className="flex min-h-0 flex-1 flex-col">
                                <div className="flex items-center gap-3 border-b border-zinc-200 px-4 py-2.5">
                                    <h1 className="min-w-0 truncate font-mono text-[13px]">
                                        <span className="text-zinc-400">{method.path.split('/')[0]}/</span>
                                        <span className="font-medium">{method.path.split('/')[1]}</span>
                                    </h1>
                                    <button
                                        type="submit"
                                        disabled={busy === 'send'}
                                        className={`${primaryButton} ml-auto min-w-24`}
                                    >
                                        {busy === 'send' ? 'Sending…' : 'Send'}
                                        <kbd className="font-sans text-xs text-white/50">{isMac ? '⌘↵' : 'Ctrl ↵'}</kbd>
                                    </button>
                                </div>
                                <div className="grid min-h-0 flex-1 grid-rows-2 lg:grid-cols-2 lg:grid-rows-1">
                                    <section className="flex min-h-0 flex-col border-b border-zinc-200 lg:border-r lg:border-b-0">
                                        <h2 className="px-4 pt-3 pb-1 text-xs font-medium text-zinc-500">Request</h2>
                                        <JsonEditor
                                            label="Request"
                                            value={request}
                                            onChange={setRequest}
                                            onSubmit={() => sendForm.current?.requestSubmit()}
                                            className="min-h-0 flex-1"
                                        />
                                    </section>
                                    <section className="flex min-h-0 flex-col bg-zinc-50/60">
                                        <ResponseHeader result={result} />
                                        {result?.ok === false ? (
                                            <p className="px-4 pb-4 font-mono text-[13px] leading-relaxed whitespace-pre-wrap text-red-700">
                                                {result.message}
                                            </p>
                                        ) : (
                                            <JsonEditor
                                                label={result ? 'Response' : 'Example response'}
                                                value={result ? result.body : JSON.stringify(method.example, null, 2)}
                                                readOnly
                                                className={`min-h-0 flex-1 ${result ? '' : 'opacity-50'}`}
                                            />
                                        )}
                                    </section>
                                </div>
                            </form>
                        ) : (
                            <div className="flex flex-1 items-center justify-center p-8 text-center text-zinc-500">
                                {catalog
                                    ? 'Pick a method to build a request.'
                                    : 'Pick a server and connect to see its services.'}
                            </div>
                        )}
                    </main>
                </div>
            </div>
        </>
    );
}

function ResponseHeader({ result }: { result?: Result }) {
    return (
        <div aria-live="polite" className="flex items-center gap-2 px-4 pt-3 pb-1 text-xs">
            <h2 className="font-medium text-zinc-500">{result ? 'Response' : 'Example response'}</h2>
            {result && (
                <span
                    className={`rounded-full px-2 py-0.5 font-medium ${result.ok ? 'bg-emerald-50 text-emerald-700' : 'bg-red-50 text-red-700'}`}
                >
                    {result.ok ? 'OK' : result.code}
                </span>
            )}
            {result?.ms !== undefined && <span className="text-zinc-400 tabular-nums">{Math.round(result.ms)} ms</span>}
        </div>
    );
}
