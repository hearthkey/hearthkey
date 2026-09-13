/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ name: NonNullable<unknown> }} Account_Sign_Out_Everywhere_DescriptionInputs */

const en_account_sign_out_everywhere_description = /** @type {(inputs: Account_Sign_Out_Everywhere_DescriptionInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`Every browser and terminal signed in as ${i?.name} is signed out, this one included. Machine identities are not affected.`)
};

const en_xa2_account_sign_out_everywhere_description = /** @type {(inputs: Account_Sign_Out_Everywhere_DescriptionInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[Èѵèŕý ƀŕòŵšèŕ àñð ťèŕɱìñàł šìĝñèð ìñ àš ${i?.name} ìš šìĝñèð òùť, ťĥìš òñè ìñçłùðèð. Ṁàçĥìñè ìðèñťìťìèš àŕè ñòť àƒƒèçťèð. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "Every browser and terminal signed in as {name} is signed out, this one included. Machine identities are not affected." |
*
* @param {Account_Sign_Out_Everywhere_DescriptionInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_sign_out_everywhere_description = /** @type {((inputs: Account_Sign_Out_Everywhere_DescriptionInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Account_Sign_Out_Everywhere_DescriptionInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_account_sign_out_everywhere_description(inputs)
	return en_account_sign_out_everywhere_description(inputs)
});