/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_Filter_PlaceholderInputs */

const en_secrets_filter_placeholder = /** @type {(inputs: Secrets_Filter_PlaceholderInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Filter by prefix, e.g. jellyfin/`)
};

const en_xa2_secrets_filter_placeholder = /** @type {(inputs: Secrets_Filter_PlaceholderInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ƒìłťèŕ ƀý þŕèƒìҳ, è.ĝ. ĵèłłýƒìñ/ ъеz ïṅ ŵóяđš ӎöгe]`)
};

/**
* | output |
* | --- |
* | "Filter by prefix, e.g. jellyfin/" |
*
* @param {Secrets_Filter_PlaceholderInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_filter_placeholder = /** @type {((inputs?: Secrets_Filter_PlaceholderInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Filter_PlaceholderInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_filter_placeholder(inputs)
	return en_secrets_filter_placeholder(inputs)
});