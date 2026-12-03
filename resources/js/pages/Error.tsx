interface Props {
    error: {
        status: number;
        message: string;
    };
}

export default function Error({ error }: Props) {
    return (
        <>
            <div className="flex min-h-screen items-center justify-center bg-white px-6 text-zinc-900">
                <main className="flex items-center gap-4 text-zinc-500">
                    <span className="border-r border-zinc-200 pr-4 text-lg font-medium text-zinc-900">
                        {error.status}
                    </span>
                    <p className="text-sm">{error.message}</p>
                </main>
            </div>
        </>
    );
}
