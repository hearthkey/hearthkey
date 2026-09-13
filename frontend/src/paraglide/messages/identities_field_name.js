/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_Field_NameInputs */

const en_identities_field_name = /** @type {(inputs: Identities_Field_NameInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Name`)
};

const en_xa2_identities_field_name = /** @type {(inputs: Identities_Field_NameInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ñàɱè ъеz]`)
};

/**
* | output |
* | --- |
* | "Name" |
*
* @param {Identities_Field_NameInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_field_name = /** @type {((inputs?: Identities_Field_NameInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_Field_NameInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_field_name(inputs)
	return en_identities_field_name(inputs)
});