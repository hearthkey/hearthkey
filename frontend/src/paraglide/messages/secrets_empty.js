/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_EmptyInputs */

const en_secrets_empty = /** @type {(inputs: Secrets_EmptyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`No secrets yet.`)
};

const en_xa2_secrets_empty = /** @type {(inputs: Secrets_EmptyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ñò šèçŕèťš ýèť. ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "No secrets yet." |
*
* @param {Secrets_EmptyInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_empty = /** @type {((inputs?: Secrets_EmptyInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_EmptyInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_empty(inputs)
	return en_secrets_empty(inputs)
});