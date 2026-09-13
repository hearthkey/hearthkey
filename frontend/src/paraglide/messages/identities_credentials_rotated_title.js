/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ name: NonNullable<unknown> }} Identities_Credentials_Rotated_TitleInputs */

const en_identities_credentials_rotated_title = /** @type {(inputs: Identities_Credentials_Rotated_TitleInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`New secret for <name>${i?.name}</name>`)
};

const en_xa2_identities_credentials_rotated_title = /** @type {(inputs: Identities_Credentials_Rotated_TitleInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[Ñèŵ šèçŕèť ƒòŕ <name>${i?.name}</name> ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "New secret for <name>{name}</name>" |
*
* @param {Identities_Credentials_Rotated_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_credentials_rotated_title = /** @type {((inputs: Identities_Credentials_Rotated_TitleInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_Credentials_Rotated_TitleInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_credentials_rotated_title(inputs)
	return en_identities_credentials_rotated_title(inputs)
});