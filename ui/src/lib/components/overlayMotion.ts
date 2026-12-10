/** Shared open/close motion for Skeleton Dialog overlays (data-state). */

/** Backdrop fade. */
export const overlayBackdropMotion =
	'transition transition-discrete duration-200 opacity-0 starting:data-[state=open]:opacity-0 data-[state=open]:opacity-100 motion-reduce:transition-none';

/**
 * Centered / bottom sheets: fade everywhere; slight scale on sm+ only.
 * Phone skips translate so it does not fight `--sheet-offset` drag.
 */
export const overlayPanelMotion =
	'transition transition-discrete duration-200 opacity-0 sm:scale-[0.98] starting:data-[state=open]:opacity-0 sm:starting:data-[state=open]:scale-[0.98] data-[state=open]:opacity-100 sm:data-[state=open]:scale-100 motion-reduce:transition-none motion-reduce:sm:scale-100';

/** Right drawer (sm+). Phone: fade only — same sheet-offset constraint. */
export const overlayDrawerMotion =
	'transition transition-discrete duration-200 opacity-0 sm:translate-x-full sm:starting:data-[state=open]:opacity-0 sm:starting:data-[state=open]:translate-x-full data-[state=open]:opacity-100 sm:data-[state=open]:translate-x-0 motion-reduce:transition-none motion-reduce:sm:translate-x-0';

/** Anchored popovers (FieldHelp, Device view). */
export const overlayPopoverMotion =
	'transition transition-discrete duration-150 opacity-0 scale-[0.98] starting:data-[state=open]:opacity-0 starting:data-[state=open]:scale-[0.98] data-[state=open]:opacity-100 data-[state=open]:scale-100 motion-reduce:transition-none';
