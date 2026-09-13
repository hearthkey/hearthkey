/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Common_Copy_To_ClipboardInputs */

const en_common_copy_to_clipboard = /** @type {(inputs: Common_Copy_To_ClipboardInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Copy to clipboard`)
};

const en_xa2_common_copy_to_clipboard = /** @type {(inputs: Common_Copy_To_ClipboardInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Çòþý ťò çłìþƀòàŕð ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "Copy to clipboard" |
*
* @param {Common_Copy_To_ClipboardInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const common_copy_to_clipboard = /** @type {((inputs?: Common_Copy_To_ClipboardInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Common_Copy_To_ClipboardInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_common_copy_to_clipboard(inputs)
	return en_common_copy_to_clipboard(inputs)
});