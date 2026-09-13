/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_Field_ValueInputs */

const en_secrets_field_value = /** @type {(inputs: Secrets_Field_ValueInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Value`)
};

const en_xa2_secrets_field_value = /** @type {(inputs: Secrets_Field_ValueInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ѵàłùè ъеz]`)
};

/**
* | output |
* | --- |
* | "Value" |
*
* @param {Secrets_Field_ValueInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_field_value = /** @type {((inputs?: Secrets_Field_ValueInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Field_ValueInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_field_value(inputs)
	return en_secrets_field_value(inputs)
});