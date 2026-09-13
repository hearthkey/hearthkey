/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Account_Server_StatusInputs */

const en_account_server_status = /** @type {(inputs: Account_Server_StatusInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`Server status…`)
};

const en_xa2_account_server_status = /** @type {(inputs: Account_Server_StatusInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Šèŕѵèŕ šťàťùš… ъеz ïṅ]`)
};

/**
* | output |
* | --- |
* | "Server status…" |
*
* @param {Account_Server_StatusInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const account_server_status = /** @type {((inputs?: Account_Server_StatusInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Account_Server_StatusInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_account_server_status(inputs)
	return en_account_server_status(inputs)
});