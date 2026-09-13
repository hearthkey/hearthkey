/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_Delete_Confirm_DescriptionInputs */

const en_secrets_delete_confirm_description = /** @type {(inputs: Secrets_Delete_Confirm_DescriptionInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Anything reading it stops getting a value. Its history stays until the key is created again.`)
};

const en_xa2_secrets_delete_confirm_description = /** @type {(inputs: Secrets_Delete_Confirm_DescriptionInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Àñýťĥìñĝ ŕèàðìñĝ ìť šťòþš ĝèťťìñĝ à ѵàłùè. Ìťš ĥìšťòŕý šťàýš ùñťìł ťĥè ķèý ìš çŕèàťèð àĝàìñ. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz]`)
};

/**
* | output |
* | --- |
* | "Anything reading it stops getting a value. Its history stays until the key is created again." |
*
* @param {Secrets_Delete_Confirm_DescriptionInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_delete_confirm_description = /** @type {((inputs?: Secrets_Delete_Confirm_DescriptionInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Delete_Confirm_DescriptionInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_delete_confirm_description(inputs)
	return en_secrets_delete_confirm_description(inputs)
});