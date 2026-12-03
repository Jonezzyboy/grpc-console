import { Form, Head } from '@inertiajs/react';

export default function Login() {
    return (
        <>
            <Head title="Log in" />
            <div className="flex min-h-screen items-center justify-center bg-white px-6 text-sm text-[#1b1b18]">
                <Form
                    action="/login"
                    method="post"
                    resetOnError={['password']}
                    className="flex w-full max-w-xs flex-col gap-3"
                >
                    {({ errors, processing }) => (
                        <>
                            <h1 className="mb-2 text-lg font-medium">gRPC console</h1>
                            <label htmlFor="email" className="font-medium">
                                Email
                            </label>
                            <input
                                id="email"
                                name="email"
                                type="email"
                                autoComplete="username"
                                required
                                autoFocus
                                aria-invalid={!!errors.email}
                                aria-describedby={errors.email ? 'email-error' : undefined}
                                className="rounded border border-[#1b1b18]/20 px-3 py-1.5"
                            />
                            {errors.email && (
                                <p id="email-error" className="text-red-700">
                                    {errors.email}
                                </p>
                            )}
                            <label htmlFor="password" className="font-medium">
                                Password
                            </label>
                            <input
                                id="password"
                                name="password"
                                type="password"
                                autoComplete="current-password"
                                required
                                className="rounded border border-[#1b1b18]/20 px-3 py-1.5"
                            />
                            <label className="flex items-center gap-1.5">
                                <input type="checkbox" name="remember" value="1" />
                                Remember me
                            </label>
                            <button
                                type="submit"
                                disabled={processing}
                                className="rounded bg-[#1b1b18] px-4 py-1.5 text-white disabled:opacity-50"
                            >
                                Log in
                            </button>
                        </>
                    )}
                </Form>
            </div>
        </>
    );
}
