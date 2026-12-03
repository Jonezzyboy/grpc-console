import { Form, Head } from '@inertiajs/react';

import { field, primaryButton } from '@/ui';

export default function Login() {
    return (
        <>
            <Head title="Log in" />
            <div className="flex min-h-screen items-center justify-center bg-zinc-50 px-6 text-sm text-zinc-900">
                <Form
                    action="/login"
                    method="post"
                    resetOnError={['password']}
                    className="flex w-full max-w-sm flex-col gap-4 rounded-xl border border-zinc-200 bg-white p-8 shadow-sm"
                >
                    {({ errors, processing }) => (
                        <>
                            <div className="mb-2">
                                <h1 className="text-base font-semibold tracking-tight">gRPC console</h1>
                                <p className="mt-1 text-zinc-500">Log in to call your services.</p>
                            </div>
                            <div className="flex flex-col gap-1.5">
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
                                    className={`${field} aria-invalid:border-red-300`}
                                />
                                {errors.email && (
                                    <p id="email-error" className="text-red-600">
                                        {errors.email}
                                    </p>
                                )}
                            </div>
                            <div className="flex flex-col gap-1.5">
                                <label htmlFor="password" className="font-medium">
                                    Password
                                </label>
                                <input
                                    id="password"
                                    name="password"
                                    type="password"
                                    autoComplete="current-password"
                                    required
                                    className={field}
                                />
                            </div>
                            <label className="flex items-center gap-2 text-zinc-600">
                                <input type="checkbox" name="remember" value="1" className="accent-zinc-900" />
                                Remember me
                            </label>
                            <button type="submit" disabled={processing} className={`${primaryButton} mt-2 py-2`}>
                                {processing ? 'Logging in…' : 'Log in'}
                            </button>
                        </>
                    )}
                </Form>
            </div>
        </>
    );
}
