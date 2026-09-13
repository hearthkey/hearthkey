/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_Credentials_Copy_AllInputs */

const en_identities_credentials_copy_all = /** @type {(inputs: Identities_Credentials_Copy_AllInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Copy all`)
};

const en_xa2_identities_credentials_copy_all = /** @type {(inputs: Identities_Credentials_Copy_AllInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Çòþý àłł ъеz]`)
};

/**
* | output |
* | --- |
* | "Copy all" |
*
* @param {Identities_Credentials_Copy_AllInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_credentials_copy_all = /** @type {((inputs?: Identities_Credentials_Copy_AllInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_Credentials_Copy_AllInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_credentials_copy_all(inputs)
	return en_identities_credentials_copy_all(inputs)
});