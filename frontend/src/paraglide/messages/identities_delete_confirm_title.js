/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ name: NonNullable<unknown> }} Identities_Delete_Confirm_TitleInputs */

const en_identities_delete_confirm_title = /** @type {(inputs: Identities_Delete_Confirm_TitleInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`Delete <name>${i?.name}</name>?`)
};

const en_xa2_identities_delete_confirm_title = /** @type {(inputs: Identities_Delete_Confirm_TitleInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[Ðèłèťè <name>${i?.name}</name>? ъеz]`)
};

/**
* | output |
* | --- |
* | "Delete <name>{name}</name>?" |
*
* @param {Identities_Delete_Confirm_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_delete_confirm_title = /** @type {((inputs: Identities_Delete_Confirm_TitleInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_Delete_Confirm_TitleInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_delete_confirm_title(inputs)
	return en_identities_delete_confirm_title(inputs)
});