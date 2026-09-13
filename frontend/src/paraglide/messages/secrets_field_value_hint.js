/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_Field_Value_HintInputs */

const en_secrets_field_value_hint = /** @type {(inputs: Secrets_Field_Value_HintInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`leave untouched to keep the current value`)
};

const en_xa2_secrets_field_value_hint = /** @type {(inputs: Secrets_Field_Value_HintInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[łèàѵè ùñťòùçĥèð ťò ķèèþ ťĥè çùŕŕèñť ѵàłùè ъеz ïṅ ŵóяđš ӎöгe]`)
};

/**
* | output |
* | --- |
* | "leave untouched to keep the current value" |
*
* @param {Secrets_Field_Value_HintInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_field_value_hint = /** @type {((inputs?: Secrets_Field_Value_HintInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Field_Value_HintInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_field_value_hint(inputs)
	return en_secrets_field_value_hint(inputs)
});