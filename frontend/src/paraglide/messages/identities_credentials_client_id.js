/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Identities_Credentials_Client_IdInputs */

const en_identities_credentials_client_id = /** @type {(inputs: Identities_Credentials_Client_IdInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Client id`)
};

const en_xa2_identities_credentials_client_id = /** @type {(inputs: Identities_Credentials_Client_IdInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Çłìèñť ìð ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Client id" |
*
* @param {Identities_Credentials_Client_IdInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const identities_credentials_client_id = /** @type {((inputs?: Identities_Credentials_Client_IdInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Identities_Credentials_Client_IdInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_identities_credentials_client_id(inputs)
	return en_identities_credentials_client_id(inputs)
});