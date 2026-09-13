/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Secrets_Version_Deleted_IdentityInputs */

const en_secrets_version_deleted_identity = /** @type {(inputs: Secrets_Version_Deleted_IdentityInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`deleted identity`)
};

const en_xa2_secrets_version_deleted_identity = /** @type {(inputs: Secrets_Version_Deleted_IdentityInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[ðèłèťèð ìðèñťìťý ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "deleted identity" |
*
* @param {Secrets_Version_Deleted_IdentityInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const secrets_version_deleted_identity = /** @type {((inputs?: Secrets_Version_Deleted_IdentityInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Secrets_Version_Deleted_IdentityInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_secrets_version_deleted_identity(inputs)
	return en_secrets_version_deleted_identity(inputs)
});