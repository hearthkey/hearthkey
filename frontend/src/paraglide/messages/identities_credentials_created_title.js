/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{ name: NonNullable<unknown> }} Identities_Credentials_Created_TitleInputs */

const en_identities_credentials_created_title = /** @type {(inputs: Identities_Credentials_Created_TitleInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`<name>${i?.name}</name> is ready`)
};

const en_xa2_identities_credentials_created_title = /** @type {(inputs: Identities_Credentials_Created_TitleInputs) => LocalizedString} */ (i) => {
	return /** @type {LocalizedString} */ (`[<name>${i?.name}</name> ìš ŕèàðý ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "<name>{name}</name> is ready" |
*
* @param {Identities_Credentials_Created_TitleInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_credentials_created_title = /** @type {((inputs: Identities_Credentials_Created_TitleInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_Credentials_Created_TitleInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_credentials_created_title(inputs)
	return en_identities_credentials_created_title(inputs)
});