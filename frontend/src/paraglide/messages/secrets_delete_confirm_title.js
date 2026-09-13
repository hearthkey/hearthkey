/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ key: NonNullable<unknown> }} Secrets_Delete_Confirm_TitleInputs */

const en_secrets_delete_confirm_title = /** @type {(inputs: Secrets_Delete_Confirm_TitleInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`Delete <key>${i?.key}</key>?`)
};

const en_xa2_secrets_delete_confirm_title = /** @type {(inputs: Secrets_Delete_Confirm_TitleInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[Ðèłèťè <key>${i?.key}</key>? ъеz]`)
};

/**
* | output |
* | --- |
* | "Delete <key>{key}</key>?" |
*
* @param {Secrets_Delete_Confirm_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_delete_confirm_title = /** @type {((inputs: Secrets_Delete_Confirm_TitleInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Delete_Confirm_TitleInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_delete_confirm_title(inputs)
	return en_secrets_delete_confirm_title(inputs)
});