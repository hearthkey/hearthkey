/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secret_Field_Click_To_LoadInputs */

const en_secret_field_click_to_load = /** @type {(inputs: Secret_Field_Click_To_LoadInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Click to load and edit the current value.`)
};

const en_xa2_secret_field_click_to_load = /** @type {(inputs: Secret_Field_Click_To_LoadInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Çłìçķ ťò łòàð àñð èðìť ťĥè çùŕŕèñť ѵàłùè. ъеz ïṅ ŵóяđš ӎöгe]`)
};

/**
* | output |
* | --- |
* | "Click to load and edit the current value." |
*
* @param {Secret_Field_Click_To_LoadInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secret_field_click_to_load = /** @type {((inputs?: Secret_Field_Click_To_LoadInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secret_Field_Click_To_LoadInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secret_field_click_to_load(inputs)
	return en_secret_field_click_to_load(inputs)
});