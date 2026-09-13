/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_NewInputs */

const en_secrets_new = /** @type {(inputs: Secrets_NewInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`New secret`)
};

const en_xa2_secrets_new = /** @type {(inputs: Secrets_NewInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ñèŵ šèçŕèť ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "New secret" |
*
* @param {Secrets_NewInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_new = /** @type {((inputs?: Secrets_NewInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_NewInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_new(inputs)
	return en_secrets_new(inputs)
});