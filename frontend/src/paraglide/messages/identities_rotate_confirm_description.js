/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_Rotate_Confirm_DescriptionInputs */

const en_identities_rotate_confirm_description = /** @type {(inputs: Identities_Rotate_Confirm_DescriptionInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`The current client secret stops working at once and a new one is shown to you once. Tokens it already holds keep working for up to an hour.`)
};

const en_xa2_identities_rotate_confirm_description = /** @type {(inputs: Identities_Rotate_Confirm_DescriptionInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥè çùŕŕèñť çłìèñť šèçŕèť šťòþš ŵòŕķìñĝ àť òñçè àñð à ñèŵ òñè ìš šĥòŵñ ťò ýòù òñçè. Ťòķèñš ìť àłŕèàðý ĥòłðš ķèèþ ŵòŕķìñĝ ƒòŕ ùþ ťò àñ ĥòùŕ. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz]`)
};

/**
* | output |
* | --- |
* | "The current client secret stops working at once and a new one is shown to you once. Tokens it already holds keep working for up to an hour." |
*
* @param {Identities_Rotate_Confirm_DescriptionInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_rotate_confirm_description = /** @type {((inputs?: Identities_Rotate_Confirm_DescriptionInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_Rotate_Confirm_DescriptionInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_rotate_confirm_description(inputs)
	return en_identities_rotate_confirm_description(inputs)
});