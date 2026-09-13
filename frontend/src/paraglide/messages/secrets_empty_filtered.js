/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_Empty_FilteredInputs */

const en_secrets_empty_filtered = /** @type {(inputs: Secrets_Empty_FilteredInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Nothing under that prefix.`)
};

const en_xa2_secrets_empty_filtered = /** @type {(inputs: Secrets_Empty_FilteredInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ñòťĥìñĝ ùñðèŕ ťĥàť þŕèƒìҳ. ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "Nothing under that prefix." |
*
* @param {Secrets_Empty_FilteredInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_empty_filtered = /** @type {((inputs?: Secrets_Empty_FilteredInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Empty_FilteredInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_empty_filtered(inputs)
	return en_secrets_empty_filtered(inputs)
});