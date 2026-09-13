/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_Value_EmptyInputs */

const en_secrets_value_empty = /** @type {(inputs: Secrets_Value_EmptyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`(empty)`)
};

const en_xa2_secrets_value_empty = /** @type {(inputs: Secrets_Value_EmptyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[(èɱþťý) ъеz]`)
};

/**
* | output |
* | --- |
* | "(empty)" |
*
* @param {Secrets_Value_EmptyInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_value_empty = /** @type {((inputs?: Secrets_Value_EmptyInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Value_EmptyInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_value_empty(inputs)
	return en_secrets_value_empty(inputs)
});