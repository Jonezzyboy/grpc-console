import { Head, Link } from '@inertiajs/react';
import { type SubmitEvent, useState } from 'react';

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

const OTHER = '';

export default function Console({ hosts }: { hosts: string[] | null }) {
    const known = hosts ?? [];
    const [target, setTarget] = useState(known[0] ?? 'localhost:50051');
    const [custom, setCustom] = useState(known.length === 0);
    const [tls, setTls] = useState(false);
    const [headers, setHeaders] = useState('');
    const [catalog, setCatalog] = useState<Catalog>();
    const services = catalog?.services ?? [];
    const [method, setMethod] = useState<Method>();
    const [request, setRequest] = useState('{}');
    const [output, setOutput] = useState('');
    const [error, setError] = useState('');
    const [busy, setBusy] = useState(false);

    async function run(work: () => Promise<void>) {
        setBusy(true);
        setError('');
        try {
            await work();
        } catch (e) {
            setError((e as Error).message);
        } finally {
            setBusy(false);
        }
    }

    function connect(e: SubmitEvent) {
        e.preventDefault();
        void run(async () => {
            const body = await post('/grpc/reflections', { target, tls, headers: parseHeaders(headers) });
            setCatalog(body);
            setMethod(undefined);
            setOutput('');
        });
    }

    function choose(m: Method) {
        setMethod(m);
        setRequest(JSON.stringify(m.template, null, 2));
        setOutput('');
        setError('');
    }

    function send(e: SubmitEvent) {
        e.preventDefault();
        if (!method) return;
        void run(async () => {
            const body = await post('/grpc/calls', {
                target,
                tls,
                headers: parseHeaders(headers),
                method: method.path,
                request,
            });
            setOutput(JSON.stringify(body.response, null, 2));
        });
    }

    return (
        <>
            <Head title="gRPC console" />
            <div className="flex h-screen flex-col bg-white text-sm text-[#1b1b18]">
                <form onSubmit={connect} className="flex flex-wrap items-center gap-3 border-b border-[#1b1b18]/10 p-4">
                    <label htmlFor="target" className="font-medium">
                        Server
                    </label>
                    {known.length > 0 && (
                        <select
                            id="target"
                            value={custom ? OTHER : target}
                            onChange={(e) => {
                                setCustom(e.target.value === OTHER);
                                setTarget(e.target.value);
                            }}
                            className="rounded border border-[#1b1b18]/20 px-3 py-1.5 font-mono"
                        >
                            {known.map((h) => (
                                <option key={h} value={h}>
                                    {h}
                                </option>
                            ))}
                            <option value={OTHER}>Other…</option>
                        </select>
                    )}
                    {custom && (
                        <input
                            id={known.length > 0 ? 'target-address' : 'target'}
                            aria-label={known.length > 0 ? 'Server address' : undefined}
                            value={target}
                            onChange={(e) => setTarget(e.target.value)}
                            placeholder="host:port"
                            className="flex-1 rounded border border-[#1b1b18]/20 px-3 py-1.5 font-mono"
                            autoFocus={known.length > 0}
                            required
                        />
                    )}
                    {!custom && <span className="flex-1" />}
                    <label className="flex items-center gap-1.5">
                        <input type="checkbox" checked={tls} onChange={(e) => setTls(e.target.checked)} />
                        TLS
                    </label>
                    <button
                        type="submit"
                        disabled={busy}
                        className="rounded bg-[#1b1b18] px-4 py-1.5 text-white disabled:opacity-50"
                    >
                        Connect
                    </button>
                    <Link href="/logout" method="post" as="button" className="text-[#706f6c] hover:text-[#1b1b18]">
                        Log out
                    </Link>
                    <label htmlFor="headers" className="sr-only">
                        Headers
                    </label>
                    <textarea
                        id="headers"
                        value={headers}
                        onChange={(e) => setHeaders(e.target.value)}
                        placeholder={'Headers, one per line\nauthorization: Bearer …'}
                        rows={2}
                        spellCheck={false}
                        className="w-full rounded border border-[#1b1b18]/20 px-3 py-1.5 font-mono"
                    />
                </form>

                <div className="flex min-h-0 flex-1 overflow-hidden">
                    <nav
                        aria-label="Services"
                        className="w-72 shrink-0 overflow-y-auto border-r border-[#1b1b18]/10 p-3"
                    >
                        {!catalog && <p className="text-[#706f6c]">Connect to list the server's services.</p>}
                        {catalog?.source === 'protos' && (
                            <p className="mb-3 rounded bg-amber-50 px-2 py-1.5 text-amber-800">
                                No server reflection, so these are described by your local .proto files.
                            </p>
                        )}
                        {catalog && services.length === 0 && (
                            <p className="text-[#706f6c]">
                                {catalog.source === 'protos'
                                    ? "None of your local .proto files describe this server's services."
                                    : 'No services found.'}
                            </p>
                        )}
                        {services.map((s) => (
                            <section key={s.name} className="mb-4">
                                <h2 className="mb-1 truncate font-medium" title={s.name}>
                                    {s.name}
                                </h2>
                                <ul>
                                    {s.methods.map((m) => (
                                        <li key={m.path}>
                                            <button
                                                type="button"
                                                onClick={() => choose(m)}
                                                disabled={m.streaming}
                                                title={
                                                    m.streaming ? 'Streaming methods are not supported yet' : undefined
                                                }
                                                aria-current={method?.path === m.path}
                                                className="w-full truncate rounded px-2 py-1 text-left font-mono aria-[current=true]:bg-[#1b1b18]/10 hover:bg-[#1b1b18]/5 disabled:text-[#706f6c]/60"
                                            >
                                                {m.path.split('/')[1]}
                                                {m.streaming && ' (stream)'}
                                            </button>
                                        </li>
                                    ))}
                                </ul>
                            </section>
                        ))}
                        {!!catalog?.skipped?.length && (
                            <details className="text-[#706f6c]">
                                <summary className="cursor-pointer">
                                    {catalog.skipped.length} proto files skipped
                                </summary>
                                <ul className="mt-1 flex flex-col gap-1 font-mono text-xs break-all">
                                    {catalog.skipped.map((e) => (
                                        <li key={e}>{e}</li>
                                    ))}
                                </ul>
                            </details>
                        )}
                    </nav>

                    <main className="flex flex-1 flex-col gap-3 overflow-y-auto p-4">
                        {error && (
                            <p role="alert" className="rounded bg-red-50 px-3 py-2 text-red-700">
                                {error}
                            </p>
                        )}
                        {method ? (
                            <form onSubmit={send} className="flex flex-col gap-3">
                                <div className="flex items-center justify-between">
                                    <h1 className="font-mono font-medium">{method.path}</h1>
                                    <button
                                        type="submit"
                                        disabled={busy}
                                        className="rounded bg-[#1b1b18] px-4 py-1.5 text-white disabled:opacity-50"
                                    >
                                        Send
                                    </button>
                                </div>
                                <label htmlFor="request" className="font-medium">
                                    Request
                                </label>
                                <textarea
                                    id="request"
                                    value={request}
                                    onChange={(e) => setRequest(e.target.value)}
                                    rows={14}
                                    spellCheck={false}
                                    className="rounded border border-[#1b1b18]/20 p-3 font-mono"
                                />
                                {output ? (
                                    <>
                                        <h2 className="font-medium">Response</h2>
                                        <pre className="overflow-x-auto rounded bg-[#1b1b18]/5 p-3 font-mono">
                                            {output}
                                        </pre>
                                    </>
                                ) : (
                                    <>
                                        <h2 className="font-medium">Example response</h2>
                                        <pre className="overflow-x-auto rounded border border-dashed border-[#1b1b18]/20 p-3 font-mono text-[#706f6c]">
                                            {JSON.stringify(method.example, null, 2)}
                                        </pre>
                                    </>
                                )}
                            </form>
                        ) : (
                            <p className="text-[#706f6c]">Pick a method to build a request.</p>
                        )}
                    </main>
                </div>
            </div>
        </>
    );
}
