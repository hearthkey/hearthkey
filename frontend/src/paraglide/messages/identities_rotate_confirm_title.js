/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ name: NonNullable<unknown> }} Identities_Rotate_Confirm_TitleInputs */

const en_identities_rotate_confirm_title = /** @type {(inputs: Identities_Rotate_Confirm_TitleInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`Rotate the secret for <name>${i?.name}</name>?`)
};

const en_xa2_identities_rotate_confirm_title = /** @type {(inputs: Identities_Rotate_Confirm_TitleInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[Ŕòťàťè ťĥè šèçŕèť ƒòŕ <name>${i?.name}</name>? ъеz ïṅ ŵóяđš]`)
};

/**
* | output |
* | --- |
* | "Rotate the secret for <name>{name}</name>?" |
*
* @param {Identities_Rotate_Confirm_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_rotate_confirm_title = /** @type {((inputs: Identities_Rotate_Confirm_TitleInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_Rotate_Confirm_TitleInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_rotate_confirm_title(inputs)
	return en_identities_rotate_confirm_title(inputs)
});