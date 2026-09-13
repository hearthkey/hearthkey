/* eslint-disable */
import { getLocale, experimentalStaticLocale } from '../runtime.js';

/** @typedef {import('../runtime.js').LocalizedString} LocalizedString */

/** @typedef {{}} Error_Login_Request_Not_FoundInputs */

const en_error_login_request_not_found = /** @type {(inputs: Error_Login_Request_Not_FoundInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`There is no such login request. Run the login command again in your terminal to get a fresh link.`)
};

const en_xa2_error_login_request_not_found = /** @type {(inputs: Error_Login_Request_Not_FoundInputs) => LocalizedString} */ () => {
	return /** @type {LocalizedString} */ (`[Ťĥèŕè ìš ñò šùçĥ łòĝìñ ŕèɋùèšť. Ŕùñ ťĥè łòĝìñ çòɱɱàñð àĝàìñ ìñ ýòùŕ ťèŕɱìñàł ťò ĝèť à ƒŕèšĥ łìñķ. ъеz ïṅ ŵóяđš ӎöгe ъеz ïṅ ŵóяđš ӎöгe ъеz]`)
};

/**
* | output |
* | --- |
* | "There is no such login request. Run the login command again in your terminal to get a fresh link." |
*
* @param {Error_Login_Request_Not_FoundInputs} inputs
* @param {{ locale?: "en" | "en-XA" }} options
* @returns {LocalizedString}
*/
export const error_login_request_not_found = /** @type {((inputs?: Error_Login_Request_Not_FoundInputs, options?: { locale?: "en" | "en-XA" }) => LocalizedString) & import('../runtime.js').MessageMetadata<Error_Login_Request_Not_FoundInputs, { locale?: "en" | "en-XA" }, {}>} */ ((inputs = {}, options = {}) => {
	const locale = experimentalStaticLocale ?? options.locale ?? getLocale()
	if (locale === "en-XA") return en_xa2_error_login_request_not_found(inputs)
	return en_error_login_request_not_found(inputs)
});