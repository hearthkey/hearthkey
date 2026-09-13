/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Common_HideInputs */

const en_common_hide = /** @type {(inputs: Common_HideInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Hide`)
};

const en_xa2_common_hide = /** @type {(inputs: Common_HideInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ĥìðè ъеz]`)
};

/**
* | output |
* | --- |
* | "Hide" |
*
* @param {Common_HideInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const common_hide = /** @type {((inputs?: Common_HideInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Common_HideInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_common_hide(inputs)
	return en_common_hide(inputs)
});