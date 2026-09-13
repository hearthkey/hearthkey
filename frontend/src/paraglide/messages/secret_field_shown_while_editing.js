/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secret_Field_Shown_While_EditingInputs */

const en_secret_field_shown_while_editing = /** @type {(inputs: Secret_Field_Shown_While_EditingInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Shown while you are editing it.`)
};

const en_xa2_secret_field_shown_while_editing = /** @type {(inputs: Secret_Field_Shown_While_EditingInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Šĥòŵñ ŵĥìłè ýòù àŕè èðìťìñĝ ìť. ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "Shown while you are editing it." |
*
* @param {Secret_Field_Shown_While_EditingInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secret_field_shown_while_editing = /** @type {((inputs?: Secret_Field_Shown_While_EditingInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secret_Field_Shown_While_EditingInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secret_field_shown_while_editing(inputs)
	return en_secret_field_shown_while_editing(inputs)
});