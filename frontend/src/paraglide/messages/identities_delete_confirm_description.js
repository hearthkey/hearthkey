/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_Delete_Confirm_DescriptionInputs */

const en_identities_delete_confirm_description = /** @type {(inputs: Identities_Delete_Confirm_DescriptionInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Its tokens are revoked immediately. Anything using its credentials stops working.`)
};

const en_xa2_identities_delete_confirm_description = /** @type {(inputs: Identities_Delete_Confirm_DescriptionInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ìťš ťòķèñš àŕè ŕèѵòķèð ìɱɱèðìàťèłý. Àñýťĥìñĝ ùšìñĝ ìťš çŕèðèñťìàłš šťòþš ŵòŕķìñĝ. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe]`)
};

/**
* | output |
* | --- |
* | "Its tokens are revoked immediately. Anything using its credentials stops working." |
*
* @param {Identities_Delete_Confirm_DescriptionInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_delete_confirm_description = /** @type {((inputs?: Identities_Delete_Confirm_DescriptionInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_Delete_Confirm_DescriptionInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_delete_confirm_description(inputs)
	return en_identities_delete_confirm_description(inputs)
});