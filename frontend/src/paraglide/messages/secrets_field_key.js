/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_Field_KeyInputs */

const en_secrets_field_key = /** @type {(inputs: Secrets_Field_KeyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Key`)
};

const en_xa2_secrets_field_key = /** @type {(inputs: Secrets_Field_KeyInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ķèý ъеz]`)
};

/**
* | output |
* | --- |
* | "Key" |
*
* @param {Secrets_Field_KeyInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_field_key = /** @type {((inputs?: Secrets_Field_KeyInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Field_KeyInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_field_key(inputs)
	return en_secrets_field_key(inputs)
});