// True when the visitor has asked their device to reduce motion.
// Every effect checks this before it animates anything.
export function prefersReducedMotion(): boolean
{
  return typeof window !== 'undefined' && window.matchMedia('(prefers-reduced-motion: reduce)').matches;
}

// True on devices with a real hover pointer (mouse or trackpad), false on touch screens.
export function hasHoverPointer(): boolean
{
  return typeof window !== 'undefined' && window.matchMedia('(hover: hover) and (pointer: fine)').matches;
}
