const pressable =
    'transition-transform duration-150 ease-out active:scale-[0.97] disabled:active:scale-100 motion-reduce:transition-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-zinc-900';

export const primaryButton = `inline-flex items-center justify-center gap-2 rounded-md bg-zinc-900 px-3 py-1.5 font-medium text-white hover:bg-zinc-800 disabled:bg-zinc-900/60 ${pressable}`;

export const ghostButton = `inline-flex items-center gap-1.5 rounded-md px-2.5 py-1.5 text-zinc-600 hover:bg-zinc-100 hover:text-zinc-900 ${pressable}`;

export const field =
    'rounded-md border border-zinc-200 bg-white px-2.5 py-1.5 outline-none placeholder:text-zinc-400 focus:border-zinc-400 focus:ring-2 focus:ring-zinc-900/10';
